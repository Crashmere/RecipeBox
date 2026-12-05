package app

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	_ "modernc.org/sqlite"

	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

const applicationID = 1380077378
const currentSchemaVersion = 2
const schema = `PRAGMA application_id=1380077378; PRAGMA user_version=2;
CREATE TABLE records(id TEXT PRIMARY KEY, revision INTEGER NOT NULL, body TEXT NOT NULL CHECK(json_valid(body)),created_at TEXT NOT NULL,updated_at TEXT NOT NULL,deleted_at TEXT);
CREATE INDEX record_updated ON records(deleted_at,updated_at DESC,id DESC);
CREATE INDEX record_purchase ON records(deleted_at,coalesce(nullif(json_extract(body,'$.purchaseDate'),''),substr(created_at,1,10)) DESC,id DESC);
CREATE TABLE media(id TEXT PRIMARY KEY,record_id TEXT REFERENCES records(id) ON DELETE CASCADE, body TEXT NOT NULL CHECK(json_valid(body)),created_at TEXT NOT NULL,removed_at TEXT);
CREATE INDEX media_record ON media(record_id);
CREATE TABLE changes(record_id TEXT NOT NULL REFERENCES records(id) ON DELETE CASCADE,revision INTEGER NOT NULL,body TEXT NOT NULL,PRIMARY KEY(record_id,revision));
CREATE TABLE operations(key TEXT PRIMARY KEY,fingerprint TEXT NOT NULL,result TEXT NOT NULL,created_at TEXT NOT NULL);
CREATE TABLE options(key TEXT PRIMARY KEY,values_json TEXT NOT NULL CHECK(json_valid(values_json)),updated_at TEXT NOT NULL);
`

type Store struct {
	DB          *sql.DB
	Dir         string
	UploadSlot  chan struct{}
	ExportSlot  chan struct{}
	MediaLimit  int64
	FreeReserve uint64
}

func Open(dir string, init bool) (*Store, error) {
	dir, e := filepath.Abs(dir)
	if e != nil {
		return nil, e
	}
	dbPath := filepath.Join(dir, "recipebox.db")
	if init {
		if e = os.MkdirAll(dir, 0700); e != nil {
			return nil, e
		}
		f, e := os.OpenFile(dbPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			return nil, e
		}
		f.Close()
	} else {
		if _, e = os.Stat(dbPath); e != nil {
			return nil, fmt.Errorf("database must exist; use init only for a new installation: %w", e)
		}
	}
	db, e := sql.Open("sqlite", "file:"+filepath.ToSlash(dbPath)+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=synchronous(FULL)")
	if e != nil {
		return nil, e
	}
	db.SetMaxOpenConns(1)
	good := false
	defer func() {
		if !good {
			db.Close()
		}
	}()
	if _, e = db.Exec("PRAGMA journal_mode=WAL"); e != nil {
		return nil, e
	}
	if init {
		if _, e = db.Exec(schema); e != nil {
			return nil, e
		}
		if e = seedInitialOptions(db); e != nil {
			return nil, e
		}
	}
	var appID, version int
	if e = db.QueryRow("PRAGMA application_id").Scan(&appID); e != nil {
		return nil, e
	}
	if e = db.QueryRow("PRAGMA user_version").Scan(&version); e != nil {
		return nil, e
	}
	if appID != applicationID || (version != 1 && version != currentSchemaVersion) {
		return nil, fmt.Errorf("incompatible database identity or schema")
	}
	if version == 1 {
		if e = migrateV1ToV2(db); e != nil {
			return nil, e
		}
	}
	for _, d := range []string{"media", "tmp"} {
		if e = os.MkdirAll(filepath.Join(dir, d), 0700); e != nil {
			return nil, e
		}
	}
	good = true
	return &Store{DB: db, Dir: dir, UploadSlot: make(chan struct{}, 1), ExportSlot: make(chan struct{}, 1), MediaLimit: 5 << 30, FreeReserve: 5 << 30}, nil
}

type queryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func load(ctx context.Context, q queryer, id string) (Record, error) {
	var f Record
	var b string
	e := q.QueryRowContext(ctx, "SELECT body FROM records WHERE id=?", id).Scan(&b)
	if errors.Is(e, sql.ErrNoRows) {
		return f, fail(404, "not_found", "记录不存在")
	}
	if e != nil {
		return f, e
	}
	e = json.Unmarshal([]byte(b), &f)
	return f, e
}
func (s *Store) Get(ctx context.Context, id string) (Record, error) { return load(ctx, s.DB, id) }
func fingerprint(method, path string, b []byte) string {
	h := sha256.Sum256(append([]byte(method+" "+path+"\n"), b...))
	return hex.EncodeToString(h[:])
}
func replay(ctx context.Context, tx *sql.Tx, key, fp string) ([]byte, error) {
	var old, b string
	e := tx.QueryRowContext(ctx, "SELECT fingerprint,result FROM operations WHERE key=?", key).Scan(&old, &b)
	if errors.Is(e, sql.ErrNoRows) {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	if old != fp {
		return nil, fail(409, "key_reused", "此提交编号已被使用，请重新核对")
	}
	return []byte(b), nil
}
func (s *Store) Write(ctx context.Context, id, key, fp string, in WriteInput) ([]byte, error) {
	b, _, e := s.write(ctx, id, key, fp, in)
	return b, e
}
func (s *Store) write(ctx context.Context, id, key, fp string, in WriteInput) ([]byte, bool, error) {
	if !idPattern.MatchString(key) {
		return nil, false, fail(400, "key", "缺少有效提交编号")
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return nil, false, e
	}
	defer tx.Rollback()
	if cached, e := replay(ctx, tx, key, fp); cached != nil || e != nil {
		return cached, cached != nil, e
	}
	b, e := apply(ctx, tx, id, key, fp, in)
	return b, false, e
}
func apply(ctx context.Context, tx *sql.Tx, id, key, fp string, in WriteInput) ([]byte, error) {
	var e error
	r := Record{ID: ID(), Kind: in.Kind, CreatedAt: now(), Logs: []CookLog{}}
	action := in.Action
	if action == "" {
		action = "save"
	}
	if id != "" {
		r, e = load(ctx, tx, id)
		if e != nil {
			return nil, e
		}
		if r.Revision != in.Revision {
			return nil, fail(409, "revision_conflict", "内容已在另一台设备更新。你的输入已保留，请刷新后核对。")
		}
		if r.DeletedAt != nil && action != "restore" {
			return nil, fail(409, "deleted", "记录已移入回收站")
		}
	} else if action != "save" {
		return nil, fail(400, "action", "请先保存记录")
	}
	rev := r.Revision
	switch action {
	case "save":
		old := r
		r = in.Record
		r.ID = old.ID
		r.Kind = old.Kind
		r.CreatedAt = old.CreatedAt
		r.DeletedAt = nil
		r.Logs = old.Logs
		if e = r.Validate(); e != nil {
			return nil, e
		}
	case "favorite":
		if r.Kind != "recipe" {
			return nil, fail(422, "kind", "仅菜谱可收藏")
		}
		r.Favorite = in.Favorite
	case "consume":
		if r.Kind != "pantry" || r.Quantity == 0 {
			return nil, fail(409, "quantity", "已经吃完了，可以编辑数量补货")
		}
		r.Quantity--
	case "pantry_adjust":
		if r.Kind != "pantry" {
			return nil, fail(422, "kind", "仅常备食品支持库存调整")
		}
		p := in.Pantry
		if p == nil || (p.Quantity == nil && p.QuantityDelta == nil && p.Category == nil && p.Unit == nil && p.Location == nil && p.PurchaseDate == nil && p.ExpiryDate == nil) {
			return nil, fail(422, "pantry", "缺少需要调整的常备食品字段")
		}
		if p.Quantity != nil && p.QuantityDelta != nil {
			return nil, fail(422, "number", "请勿同时指定目标数量与增减量")
		}
		if p.QuantityDelta != nil {
			next := r.Quantity + *p.QuantityDelta
			if next < 0 || next > 9999 {
				return nil, fail(422, "number", "请检查数量范围（0–9999）")
			}
			r.Quantity = next
		}
		if p.Quantity != nil {
			if *p.Quantity < 0 || *p.Quantity > 9999 {
				return nil, fail(422, "number", "请检查数量范围（0–9999）")
			}
			r.Quantity = *p.Quantity
		}
		if p.Category != nil {
			cat := strings.TrimSpace(*p.Category)
			if utf8.RuneCountInString(cat) > 40 {
				return nil, fail(422, "limit", "分类最多 40 字")
			}
			r.Category = cat
		}
		if p.Unit != nil {
			unit := strings.TrimSpace(*p.Unit)
			if utf8.RuneCountInString(unit) > 100 {
				return nil, fail(422, "text", "位置或单位过长")
			}
			r.Unit = unit
		}
		if p.Location != nil {
			loc := strings.TrimSpace(*p.Location)
			if utf8.RuneCountInString(loc) > 100 {
				return nil, fail(422, "text", "位置或单位过长")
			}
			r.Location = loc
		}
		if p.PurchaseDate != nil {
			if !validDate(*p.PurchaseDate) {
				return nil, fail(422, "date", "日期格式应为 年-月-日")
			}
			r.PurchaseDate = *p.PurchaseDate
		}
		if p.ExpiryDate != nil {
			if !validDate(*p.ExpiryDate) {
				return nil, fail(422, "date", "日期格式应为 年-月-日")
			}
			r.ExpiryDate = *p.ExpiryDate
		}
		if r.PurchaseDate != "" && r.ExpiryDate != "" && r.ExpiryDate < r.PurchaseDate {
			return nil, fail(422, "date", "到期日期不能早于购买日期")
		}
	case "log":
		if r.Kind != "recipe" {
			return nil, fail(422, "kind", "仅菜谱有下厨记录")
		}
		l := in.Log
		if e = l.Validate(); e != nil {
			return nil, e
		}
		if l.ID == "" {
			if len(r.Logs) >= 1000 {
				return nil, fail(422, "limit", "此菜谱下厨记录已达 1000 条")
			}
			l.ID = ID()
			r.Logs = append(r.Logs, l)
		} else {
			found := false
			for i := range r.Logs {
				if r.Logs[i].ID == l.ID {
					if l.PhotoIDs == nil {
						l.PhotoIDs = r.Logs[i].PhotoIDs
					}
					r.Logs[i] = l
					found = true
				}
			}
			if !found {
				return nil, fail(404, "log", "下厨记录不存在")
			}
		}
	case "remove_log":
		found := false
		for i, l := range r.Logs {
			if l.ID == in.Log.ID {
				r.Logs = append(r.Logs[:i], r.Logs[i+1:]...)
				found = true
				break
			}
		}
		if !found {
			return nil, fail(404, "log", "下厨记录不存在")
		}
	case "delete":
		t := now()
		r.DeletedAt = &t
	case "restore":
		if r.DeletedAt == nil {
			return nil, fail(409, "restore", "记录不在回收站")
		}
		t, _ := time.Parse(time.RFC3339Nano, *r.DeletedAt)
		if time.Since(t) > 30*24*time.Hour {
			return nil, fail(410, "expired", "回收期限已过")
		}
		r.DeletedAt = nil
	default:
		return nil, fail(400, "action", "未知操作")
	}
	r.Revision = rev + 1
	r.UpdatedAt = now()
	syncPhotos := action == "save" || action == "log" || action == "remove_log"
	photoIDs := r.AllPhotoIDs()
	if syncPhotos {
		for _, mid := range photoIDs {
			var owner, removed sql.NullString
			var created string
			e = tx.QueryRowContext(ctx, "SELECT record_id,removed_at,created_at FROM media WHERE id=?", mid).Scan(&owner, &removed, &created)
			if e != nil {
				return nil, fail(422, "photos", "照片不存在，请重新上传")
			}
			t, _ := time.Parse(time.RFC3339Nano, created)
			if (owner.Valid && owner.String != r.ID) || removed.Valid || (!owner.Valid && time.Since(t) > 24*time.Hour) {
				return nil, fail(422, "photos", "照片已过期或属于其他记录，请重新上传")
			}
		}
	}
	body, _ := json.Marshal(r)
	_, e = tx.ExecContext(ctx, "INSERT INTO records(id,revision,body,created_at,updated_at,deleted_at) VALUES(?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET revision=excluded.revision,body=excluded.body,updated_at=excluded.updated_at,deleted_at=excluded.deleted_at", r.ID, r.Revision, string(body), r.CreatedAt, r.UpdatedAt, r.DeletedAt)
	if e != nil {
		return nil, e
	}
	if syncPhotos {
		if _, e = tx.ExecContext(ctx, "UPDATE media SET removed_at=? WHERE record_id=? AND removed_at IS NULL", r.UpdatedAt, r.ID); e != nil {
			return nil, e
		}
		for _, mid := range photoIDs {
			if _, e = tx.ExecContext(ctx, "UPDATE media SET record_id=?,removed_at=NULL WHERE id=?", r.ID, mid); e != nil {
				return nil, e
			}
		}
	}
	if action == "save" || action == "pantry_adjust" {
		if e = rememberRecordOptionsTx(ctx, tx, r); e != nil {
			return nil, e
		}
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO changes VALUES(?,?,?)", r.ID, r.Revision, string(body)); e != nil {
		return nil, e
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO operations VALUES(?,?,?,?)", key, fp, string(body), now()); e != nil {
		return nil, e
	}
	return body, tx.Commit()
}
func (s *Store) List(ctx context.Context, trash bool) ([]Record, error) {
	where := "deleted_at IS NULL"
	if trash {
		where = "deleted_at IS NOT NULL"
	}
	rows, e := s.DB.QueryContext(ctx, "SELECT body FROM records WHERE "+where+" ORDER BY updated_at DESC,id DESC")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Record{}
	for rows.Next() {
		var b string
		var r Record
		if e = rows.Scan(&b); e != nil {
			return nil, e
		}
		if e = json.Unmarshal([]byte(b), &r); e != nil {
			return nil, e
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

var optionKeys = []string{
	"recipeCategories",
	"pantryCategories",
	"pantryLocations",
	"pantryUnits",
	"recipeTags",
	"cookLogPrompts",
}

func defaultOptionSet() OptionSet {
	return OptionSet{
		RecipeCategories: []string{"家常菜"},
		PantryCategories: []string{"方便速食"},
		PantryLocations:  []string{"冰箱冷藏", "橱柜"},
		PantryUnits:      []string{"份", "包", "袋", "瓶", "盒"},
		RecipeTags:       []string{"下饭", "快手", "家常"},
		CookLogPrompts:   []string{"味道刚刚好", "下次少放点盐", "火候完美", "家人光盘", "汤汁浓郁"},
	}
}

func sortByFreq(counts map[string]int) []string {
	type kv struct {
		k string
		n int
	}
	list := make([]kv, 0, len(counts))
	for k, n := range counts {
		list = append(list, kv{k, n})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].n != list[j].n {
			return list[i].n > list[j].n
		}
		return list[i].k < list[j].k
	})
	out := make([]string, len(list))
	for i, item := range list {
		out[i] = item.k
	}
	return out
}

func putOptionTx(ctx context.Context, tx *sql.Tx, key string, vals []string, ts string) error {
	if vals == nil {
		vals = []string{}
	}
	b, e := json.Marshal(vals)
	if e != nil {
		return e
	}
	_, e = tx.ExecContext(ctx, "INSERT INTO options(key,values_json,updated_at) VALUES(?,?,?) ON CONFLICT(key) DO UPDATE SET values_json=excluded.values_json,updated_at=excluded.updated_at", key, string(b), ts)
	return e
}

func seedInitialOptions(db *sql.DB) error {
	tx, e := db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	defs := defaultOptionSet()
	ts := now()
	pairs := []struct {
		k string
		v []string
	}{
		{"recipeCategories", defs.RecipeCategories},
		{"pantryCategories", defs.PantryCategories},
		{"pantryLocations", defs.PantryLocations},
		{"pantryUnits", defs.PantryUnits},
		{"recipeTags", defs.RecipeTags},
		{"cookLogPrompts", defs.CookLogPrompts},
	}
	for _, p := range pairs {
		if e = putOptionTx(context.Background(), tx, p.k, p.v, ts); e != nil {
			return e
		}
	}
	return tx.Commit()
}

func migrateV1ToV2(db *sql.DB) error {
	tx, e := db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = tx.Exec(`CREATE TABLE IF NOT EXISTS options(key TEXT PRIMARY KEY,values_json TEXT NOT NULL CHECK(json_valid(values_json)),updated_at TEXT NOT NULL)`); e != nil {
		return e
	}
	rows, e := tx.Query("SELECT body FROM records WHERE deleted_at IS NULL")
	if e != nil {
		return e
	}
	rCats := map[string]int{}
	pCats := map[string]int{}
	pLocs := map[string]int{}
	pUnits := map[string]int{}
	rTags := map[string]int{}
	for rows.Next() {
		var b string
		var r Record
		if e = rows.Scan(&b); e != nil {
			rows.Close()
			return e
		}
		if e = json.Unmarshal([]byte(b), &r); e != nil {
			rows.Close()
			return e
		}
		if r.Kind == "recipe" {
			if c := strings.TrimSpace(r.Category); c != "" {
				rCats[c]++
			}
			for _, t := range r.Tags {
				if clean := strings.TrimSpace(t); clean != "" {
					rTags[clean]++
				}
			}
		} else if r.Kind == "pantry" {
			if c := strings.TrimSpace(r.Category); c != "" {
				pCats[c]++
			}
			if l := strings.TrimSpace(r.Location); l != "" {
				pLocs[l]++
			}
			if u := strings.TrimSpace(r.Unit); u != "" {
				pUnits[u]++
			}
		}
	}
	if e = rows.Err(); e != nil {
		rows.Close()
		return e
	}
	rows.Close()

	defs := defaultOptionSet()
	pick := func(extracted, fallback []string) []string {
		if len(extracted) > 0 {
			return extracted
		}
		return fallback
	}
	ts := now()
	pairs := []struct {
		k string
		v []string
	}{
		{"recipeCategories", pick(sortByFreq(rCats), defs.RecipeCategories)},
		{"pantryCategories", pick(sortByFreq(pCats), defs.PantryCategories)},
		{"pantryLocations", pick(sortByFreq(pLocs), defs.PantryLocations)},
		{"pantryUnits", pick(sortByFreq(pUnits), defs.PantryUnits)},
		{"recipeTags", pick(sortByFreq(rTags), defs.RecipeTags)},
		{"cookLogPrompts", defs.CookLogPrompts},
	}
	for _, p := range pairs {
		if e = putOptionTx(context.Background(), tx, p.k, p.v, ts); e != nil {
			return e
		}
	}
	if _, e = tx.Exec(fmt.Sprintf("PRAGMA user_version=%d", currentSchemaVersion)); e != nil {
		return e
	}
	return tx.Commit()
}

func getOptionTx(ctx context.Context, q queryer, key string) ([]string, error) {
	var b string
	e := q.QueryRowContext(ctx, "SELECT values_json FROM options WHERE key=?", key).Scan(&b)
	if errors.Is(e, sql.ErrNoRows) {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	var out []string
	if e = json.Unmarshal([]byte(b), &out); e != nil {
		return nil, e
	}
	return out, nil
}

func (s *Store) GetOptions(ctx context.Context) (OptionSet, error) {
	defs := defaultOptionSet()
	loadKey := func(k string, fb []string) ([]string, error) {
		v, e := getOptionTx(ctx, s.DB, k)
		if e != nil {
			return nil, e
		}
		if v == nil {
			return fb, nil
		}
		return v, nil
	}
	var out OptionSet
	var e error
	if out.RecipeCategories, e = loadKey("recipeCategories", defs.RecipeCategories); e != nil {
		return out, e
	}
	if out.PantryCategories, e = loadKey("pantryCategories", defs.PantryCategories); e != nil {
		return out, e
	}
	if out.PantryLocations, e = loadKey("pantryLocations", defs.PantryLocations); e != nil {
		return out, e
	}
	if out.PantryUnits, e = loadKey("pantryUnits", defs.PantryUnits); e != nil {
		return out, e
	}
	if out.RecipeTags, e = loadKey("recipeTags", defs.RecipeTags); e != nil {
		return out, e
	}
	if out.CookLogPrompts, e = loadKey("cookLogPrompts", defs.CookLogPrompts); e != nil {
		return out, e
	}
	return out, nil
}

func (s *Store) UpdateOptions(ctx context.Context, patch OptionPatch) (OptionSet, error) {
	if patch.RecipeCategories == nil && patch.PantryCategories == nil && patch.PantryLocations == nil && patch.PantryUnits == nil && patch.RecipeTags == nil && patch.CookLogPrompts == nil {
		return OptionSet{}, fail(422, "options", "缺少需要更新的选项")
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return OptionSet{}, e
	}
	defer tx.Rollback()
	ts := now()
	applyKey := func(key string, ptr *[]string, maxLen int) error {
		if ptr == nil {
			return nil
		}
		cleaned, err := cleanOptionList(*ptr, maxLen)
		if err != nil {
			return err
		}
		return putOptionTx(ctx, tx, key, cleaned, ts)
	}
	if e = applyKey("recipeCategories", patch.RecipeCategories, 40); e != nil {
		return OptionSet{}, e
	}
	if e = applyKey("pantryCategories", patch.PantryCategories, 40); e != nil {
		return OptionSet{}, e
	}
	if e = applyKey("pantryLocations", patch.PantryLocations, 100); e != nil {
		return OptionSet{}, e
	}
	if e = applyKey("pantryUnits", patch.PantryUnits, 100); e != nil {
		return OptionSet{}, e
	}
	if e = applyKey("recipeTags", patch.RecipeTags, 40); e != nil {
		return OptionSet{}, e
	}
	if e = applyKey("cookLogPrompts", patch.CookLogPrompts, 100); e != nil {
		return OptionSet{}, e
	}
	if e = tx.Commit(); e != nil {
		return OptionSet{}, e
	}
	return s.GetOptions(ctx)
}

func appendOptionTx(ctx context.Context, tx *sql.Tx, key string, additions []string, ts string) error {
	if len(additions) == 0 {
		return nil
	}
	cur, e := getOptionTx(ctx, tx, key)
	if e != nil {
		return e
	}
	seen := map[string]bool{}
	for _, item := range cur {
		seen[item] = true
	}
	changed := false
	for _, add := range additions {
		add = strings.TrimSpace(add)
		if add != "" && !seen[add] && len(cur) < 100 {
			seen[add] = true
			cur = append(cur, add)
			changed = true
		}
	}
	if !changed {
		return nil
	}
	return putOptionTx(ctx, tx, key, cur, ts)
}

func rememberRecordOptionsTx(ctx context.Context, tx *sql.Tx, r Record) error {
	ts := now()
	if r.Kind == "recipe" {
		if e := appendOptionTx(ctx, tx, "recipeCategories", []string{r.Category}, ts); e != nil {
			return e
		}
		return appendOptionTx(ctx, tx, "recipeTags", r.Tags, ts)
	}
	if r.Kind == "pantry" {
		if e := appendOptionTx(ctx, tx, "pantryCategories", []string{r.Category}, ts); e != nil {
			return e
		}
		if e := appendOptionTx(ctx, tx, "pantryLocations", []string{r.Location}, ts); e != nil {
			return e
		}
		return appendOptionTx(ctx, tx, "pantryUnits", []string{r.Unit}, ts)
	}
	return nil
}
