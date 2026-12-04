import { type Entry, type Ingredient, expiryDays, today } from "./types";

export const RECIPE_TAG_PRESETS = [
  "下饭",
  "快手",
  "家常",
  "秋冬暖胃",
  "清淡",
  "宴客硬菜",
  "孩子爱吃",
  "汤汁浓郁",
];

export const PANTRY_UNITS = ["包", "袋", "瓶", "盒", "罐", "份", "把", "桶", "箱"];

export const PANTRY_LOCATION_PRESETS = [
  "厨房上层橱柜",
  "冰箱冷藏",
  "冰箱冷冻",
  "调料架",
  "备餐抽屉",
  "台面置物架",
];

export const RECIPE_MINUTE_PRESETS = [15, 30, 45, 60];
export const RECIPE_SERVING_PRESETS = [1, 2, 3, 4, 6];

export const SHELF_LIFE_PRESETS = [
  { label: "+7 天", days: 7 },
  { label: "+1 个月", days: 30 },
  { label: "+3 个月", days: 90 },
  { label: "+6 个月", days: 180 },
  { label: "+1 年", days: 365 },
];

/**
 * Parse bulk pasted ingredient lines.
 * Supports leading bullets/numbering and separators (`:`, `：`, `-`, `—`, tab, whitespace).
 */
export function parseBulkIngredients(raw: string): Ingredient[] {
  return String(raw || "")
    .split(/\r?\n/)
    .map((line) =>
      line
        .replace(/^\s*(?:[\d一二三四五六七八九十]+[.、)\s]+|[-•·*]\s+)/, "")
        .trim(),
    )
    .filter(Boolean)
    .map((line) => {
      const sepMatch = line.match(/^([^:：\-—\t]+?)\s*[:：\-—\t]\s*(.+)$/);
      if (sepMatch) {
        return {
          name: sepMatch[1].trim().slice(0, 100),
          amount: sepMatch[2].trim().slice(0, 100),
        };
      }
      const parts = line.split(/\s+/);
      if (parts.length >= 2) {
        return {
          name: parts[0].slice(0, 100),
          amount: parts.slice(1).join(" ").slice(0, 100),
        };
      }
      return { name: line.slice(0, 100), amount: "" };
    })
    .filter((item) => item.name.length > 0);
}

/**
 * Parse bulk pasted cooking steps.
 * Strips common leading numbering like "1.", "1、", "第一步：", "步骤 1：".
 */
export function parseBulkSteps(raw: string): string[] {
  const normalized = String(raw || "").trim();
  if (!normalized) return [];
  const rawLines = normalized.split(/\r?\n/);
  return rawLines
    .map((line) =>
      line
        .replace(
          /^\s*(?:第[一二三四五六七八九十百\d]+步[:：\s]*|步骤\s*\d+[:：\s]*|\d+[.、)\s]+|[-•·*]\s+)/,
          "",
        )
        .trim(),
    )
    .filter(Boolean)
    .map((s) => s.slice(0, 4000));
}

export function addDaysISO(baseDate: string, days: number): string {
  const seed = baseDate && /^\d{4}-\d{2}-\d{2}$/.test(baseDate) ? baseDate : today();
  const dt = new Date(seed + "T00:00:00Z");
  if (Number.isNaN(dt.getTime())) return today();
  dt.setUTCDate(dt.getUTCDate() + days);
  return dt.toISOString().slice(0, 10);
}

export interface FreshnessInfo {
  tone: "sage" | "amber" | "danger" | "muted";
  label: string;
  days: number | null;
}

export function pantryFreshnessInfo(expiryDate: string, quantity: number): FreshnessInfo {
  if (Number(quantity) <= 0) {
    return {
      tone: "muted",
      label: "已吃完 · 补货增加数量后自动恢复到期提醒",
      days: null,
    };
  }
  const d = expiryDays(expiryDate);
  if (d === null) {
    return {
      tone: "muted",
      label: "未设置到期日 · 可点击下方保质期一键推算",
      days: null,
    };
  }
  if (d < 0) {
    return {
      tone: "danger",
      label: `已过期 ${-d} 天 · 食用前请务必检查包装与气味`,
      days: d,
    };
  }
  if (d === 0) {
    return {
      tone: "amber",
      label: "今天到期 · 建议优先安排享用",
      days: d,
    };
  }
  if (d <= 30) {
    return {
      tone: "amber",
      label: `临期提醒 · 还有 ${d} 天到期`,
      days: d,
    };
  }
  return {
    tone: "sage",
    label: `状态充裕 · 还有 ${d} 天到期`,
    days: d,
  };
}

export function extractFrequentTags(records: Entry[], limit = 10): string[] {
  const counts = new Map<string, number>();
  for (const r of records) {
    if (r.kind !== "recipe" || r.deletedAt) continue;
    for (const t of r.tags || []) {
      const clean = t.trim();
      if (clean) counts.set(clean, (counts.get(clean) || 0) + 1);
    }
  }
  const sorted = [...counts.entries()]
    .sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0], "zh-CN"))
    .map(([k]) => k);
  return [...new Set([...sorted, ...RECIPE_TAG_PRESETS])].slice(0, limit);
}

export function extractFrequentLocations(records: Entry[], limit = 8): string[] {
  const counts = new Map<string, number>();
  for (const r of records) {
    if (r.kind !== "pantry" || r.deletedAt) continue;
    const loc = (r.location || "").trim();
    if (loc) counts.set(loc, (counts.get(loc) || 0) + 1);
  }
  const sorted = [...counts.entries()]
    .sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0], "zh-CN"))
    .map(([k]) => k);
  return [...new Set([...sorted, ...PANTRY_LOCATION_PRESETS])].slice(0, limit);
}

/**
 * Canonicalize an Entry for dirty-state comparison and zero-ghost-draft persistence.
 */
export function canonicalEntry(e: Entry): Entry {
  return {
    id: e.id || "",
    kind: e.kind === "pantry" ? "pantry" : "recipe",
    revision: Number(e.revision || 0),
    name: (e.name || "").trim(),
    category: (e.category || "").trim(),
    notes: (e.notes || "").trim(),
    tags: [...new Set((e.tags || []).map((t) => t.trim()).filter(Boolean))],
    ingredients:
      e.kind === "pantry"
        ? []
        : (e.ingredients || [])
            .map((i) => ({
              name: (i.name || "").trim(),
              amount: (i.amount || "").trim(),
            }))
            .filter((i) => i.name || i.amount),
    steps:
      e.kind === "pantry"
        ? []
        : (e.steps || []).map((s) => s.trim()).filter(Boolean),
    minutes: Number(e.minutes || 0),
    servings: Number(e.servings || 0),
    favorite: Boolean(e.favorite),
    logs: e.logs || [],
    photoIds: [...(e.photoIds || [])],
    quantity: Number(e.quantity ?? 0),
    unit: (e.unit || "").trim(),
    location: (e.location || "").trim(),
    purchaseDate: e.purchaseDate || "",
    expiryDate: e.expiryDate || "",
    createdAt: e.createdAt || "",
    updatedAt: e.updatedAt || "",
    deletedAt: e.deletedAt ?? null,
  };
}

export interface ConflictDiffRow {
  key: string;
  label: string;
  serverText: string;
  localText: string;
  changed: boolean;
}

function formatIngredientsText(items: Ingredient[]): string {
  const clean = items.filter((i) => i.name.trim() || i.amount.trim());
  if (!clean.length) return "（空）";
  return clean.map((i) => `${i.name}${i.amount ? " " + i.amount : ""}`).join("、");
}

function formatStepsText(steps: string[]): string {
  const clean = steps.map((s) => s.trim()).filter(Boolean);
  if (!clean.length) return "（空）";
  return clean.map((s, idx) => `${idx + 1}. ${s}`).join("\n");
}

export function buildConflictDiffs(server: Entry, local: Entry): ConflictDiffRow[] {
  const s = canonicalEntry(server);
  const l = canonicalEntry(local);

  if (s.kind === "pantry") {
    return [
      {
        key: "name",
        label: "食品名称",
        serverText: s.name || "（未填写）",
        localText: l.name || "（未填写）",
        changed: s.name !== l.name,
      },
      {
        key: "category",
        label: "分类",
        serverText: s.category || "（未分类）",
        localText: l.category || "（未分类）",
        changed: s.category !== l.category,
      },
      {
        key: "stock",
        label: "剩余数量与单位",
        serverText: `${s.quantity} ${s.unit || "份"}`,
        localText: `${l.quantity} ${l.unit || "份"}`,
        changed: s.quantity !== l.quantity || (s.unit || "份") !== (l.unit || "份"),
      },
      {
        key: "location",
        label: "存放位置",
        serverText: s.location || "（未填写）",
        localText: l.location || "（未填写）",
        changed: s.location !== l.location,
      },
      {
        key: "purchaseDate",
        label: "购买日期",
        serverText: s.purchaseDate || "（未设置）",
        localText: l.purchaseDate || "（未设置）",
        changed: s.purchaseDate !== l.purchaseDate,
      },
      {
        key: "expiryDate",
        label: "到期日期",
        serverText: s.expiryDate || "（未设置）",
        localText: l.expiryDate || "（未设置）",
        changed: s.expiryDate !== l.expiryDate,
      },
      {
        key: "notes",
        label: "备注",
        serverText: s.notes || "（无）",
        localText: l.notes || "（无）",
        changed: s.notes !== l.notes,
      },
      {
        key: "photos",
        label: "包装照片",
        serverText: `${s.photoIds.length} 张`,
        localText: `${l.photoIds.length} 张`,
        changed: JSON.stringify(s.photoIds) !== JSON.stringify(l.photoIds),
      },
    ];
  }

  return [
    {
      key: "name",
      label: "菜名",
      serverText: s.name || "（未填写）",
      localText: l.name || "（未填写）",
      changed: s.name !== l.name,
    },
    {
      key: "category",
      label: "分类",
      serverText: s.category || "（未分类）",
      localText: l.category || "（未分类）",
      changed: s.category !== l.category,
    },
    {
      key: "meta",
      label: "用时与份量",
      serverText: `${s.minutes ? s.minutes + " 分钟" : "未填用时"} · ${s.servings ? s.servings + " 人份" : "未填人数"}`,
      localText: `${l.minutes ? l.minutes + " 分钟" : "未填用时"} · ${l.servings ? l.servings + " 人份" : "未填人数"}`,
      changed: s.minutes !== l.minutes || s.servings !== l.servings,
    },
    {
      key: "favorite",
      label: "拿手好菜收藏",
      serverText: s.favorite ? "已收藏" : "未收藏",
      localText: l.favorite ? "已收藏" : "未收藏",
      changed: s.favorite !== l.favorite,
    },
    {
      key: "tags",
      label: "标签",
      serverText: s.tags.length ? s.tags.join("、") : "（无）",
      localText: l.tags.length ? l.tags.join("、") : "（无）",
      changed: JSON.stringify(s.tags) !== JSON.stringify(l.tags),
    },
    {
      key: "ingredients",
      label: "准备食材",
      serverText: formatIngredientsText(s.ingredients),
      localText: formatIngredientsText(l.ingredients),
      changed: JSON.stringify(s.ingredients) !== JSON.stringify(l.ingredients),
    },
    {
      key: "steps",
      label: "开始做菜",
      serverText: formatStepsText(s.steps),
      localText: formatStepsText(l.steps),
      changed: JSON.stringify(s.steps) !== JSON.stringify(l.steps),
    },
    {
      key: "notes",
      label: "这道菜的小故事",
      serverText: s.notes || "（无）",
      localText: l.notes || "（无）",
      changed: s.notes !== l.notes,
    },
    {
      key: "photos",
      label: "美味留影",
      serverText: `${s.photoIds.length} 张`,
      localText: `${l.photoIds.length} 张`,
      changed: JSON.stringify(s.photoIds) !== JSON.stringify(l.photoIds),
    },
  ];
}
