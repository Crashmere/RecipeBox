<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useRoute, useRouter } from "vue-router";
import { api, base, media, notify, write } from "../api";
import { indexCardStyle } from "../categoryStyle";
import { type Entry, recipeCategories } from "../types";
import { moreSheetOpen } from "../shell";
import Icon from "../components/Icon.vue";
import Modal from "../components/Modal.vue";

type SortKey = "recent" | "frequent" | "quick" | "name";
type ViewMode = "grid" | "list";

const SORT_OPTIONS: { value: SortKey; label: string }[] = [
  { value: "recent", label: "最近更新" },
  { value: "frequent", label: "常做的菜" },
  { value: "quick", label: "用时最短" },
  { value: "name", label: "菜名排序" },
];

const VIEW_STORAGE_KEY = "recipebox:library:view";

const route = useRoute();
const router = useRouter();

const entries = ref<Entry[]>([]);
const loading = ref(true);
const error = ref("");

// Filter & view state hydrated from URL query
const q = ref(typeof route.query.q === "string" ? route.query.q : "");
const category = ref(
  typeof route.query.cat === "string" && route.query.cat
    ? route.query.cat
    : "全部",
);
const favorite = ref(route.query.fav === "1");
const quickOnly = ref(route.query.quick === "1");
const sort = ref<SortKey>(
  SORT_OPTIONS.some((o) => o.value === route.query.sort)
    ? (route.query.sort as SortKey)
    : "recent",
);

function loadStoredView(): ViewMode {
  try {
    return localStorage.getItem(VIEW_STORAGE_KEY) === "list" ? "list" : "grid";
  } catch {
    return "grid";
  }
}
const viewMode = ref<ViewMode>(loadStoredView());

// Interactive UI state
const sortOpen = ref(false);
const sortWrapDesktop = ref<HTMLElement>();
const sortWrapMobile = ref<HTMLElement>();
const desktopSearchInput = ref<HTMLInputElement>();
const mobileSearchInput = ref<HTMLInputElement>();

// Optimistic per-item favorite toggle tracking
const pendingFavIds = ref<Set<string>>(new Set());
const justLikedId = ref("");
let likePopTimer: ReturnType<typeof setTimeout> | undefined;

// "今天吃什么" interactive picker state
const pickerOpen = ref(false);
const pickerRecipeId = ref("");
const pickerRollKey = ref(0);

let fetchAbort: AbortController | null = null;

async function load() {
  fetchAbort?.abort();
  fetchAbort = new AbortController();
  error.value = "";
  loading.value = true;
  try {
    const all = await api<Entry[]>("records", { signal: fetchAbort.signal });
    entries.value = all.filter((x) => x.kind === "recipe");
  } catch (e) {
    if (fetchAbort.signal.aborted) return;
    error.value = (e as Error).message;
  } finally {
    loading.value = false;
  }
}

// Keep URL query synchronized via replaceState so detail -> Back & refresh keep filters
watch(
  [q, category, favorite, quickOnly, sort],
  () => {
    const nextQuery: Record<string, string> = {};
    if (q.value.trim()) nextQuery.q = q.value.trim();
    if (category.value !== "全部") nextQuery.cat = category.value;
    if (favorite.value) nextQuery.fav = "1";
    if (quickOnly.value) nextQuery.quick = "1";
    if (sort.value !== "recent") nextQuery.sort = sort.value;

    const current = route.query;
    const keys = new Set([...Object.keys(current), ...Object.keys(nextQuery)]);
    let changed = false;
    for (const k of keys) {
      if ((current[k] || "") !== (nextQuery[k] || "")) {
        changed = true;
        break;
      }
    }
    if (changed) {
      router.replace({ query: nextQuery });
    }
  },
  { flush: "post" },
);

watch(viewMode, (mode) => {
  try {
    localStorage.setItem(VIEW_STORAGE_KEY, mode);
  } catch {}
});

// Keyboard shortcuts: "/" focuses search (respecting active inputs, IME & modifiers), "Esc" closes sort popover
let swallowNextSlash = false;
let swallowTimer: ReturnType<typeof setTimeout> | undefined;

function onSearchBeforeInput(e: Event) {
  const ie = e as InputEvent;
  if (swallowNextSlash && ie.data === "/") {
    swallowNextSlash = false;
    clearTimeout(swallowTimer);
    ie.preventDefault();
  }
}

function onGlobalKeydown(e: KeyboardEvent) {
  if (e.isComposing || e.keyCode === 229) return;
  if (e.key === "Escape" && sortOpen.value) {
    sortOpen.value = false;
    return;
  }
  if (
    e.key === "/" &&
    !e.metaKey &&
    !e.ctrlKey &&
    !e.altKey &&
    !pickerOpen.value &&
    !moreSheetOpen.value
  ) {
    const tag = (document.activeElement as HTMLElement | null)?.tagName;
    if (tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT") return;
    const target =
      window.innerWidth <= 760
        ? mobileSearchInput.value
        : desktopSearchInput.value;
    if (target) {
      e.preventDefault();
      e.stopPropagation();
      swallowNextSlash = true;
      clearTimeout(swallowTimer);
      swallowTimer = setTimeout(() => {
        swallowNextSlash = false;
      }, 150);
      target.focus();
    }
  }
}

function onDocumentClick(e: MouseEvent) {
  if (!sortOpen.value) return;
  const node = e.target as Node;
  if (
    !sortWrapDesktop.value?.contains(node) &&
    !sortWrapMobile.value?.contains(node)
  ) {
    sortOpen.value = false;
  }
}

onMounted(() => {
  load();
  window.addEventListener("keydown", onGlobalKeydown, true);
  document.addEventListener("click", onDocumentClick);
});

onBeforeUnmount(() => {
  fetchAbort?.abort();
  clearTimeout(likePopTimer);
  clearTimeout(swallowTimer);
  window.removeEventListener("keydown", onGlobalKeydown, true);
  document.removeEventListener("click", onDocumentClick);
});

const filtered = computed(() => {
  const query = q.value.trim().toLowerCase();
  const list = entries.value.filter((x) => {
    if (category.value !== "全部" && x.category !== category.value)
      return false;
    if (favorite.value && !x.favorite) return false;
    if (quickOnly.value && (!x.minutes || x.minutes > 30)) return false;
    if (!query) return true;
    return [
      x.name,
      x.notes,
      x.category,
      ...x.tags,
      ...x.ingredients.map((i) => i.name),
    ]
      .join(" ")
      .toLowerCase()
      .includes(query);
  });
  if (sort.value === "frequent")
    list.sort((a, b) => b.logs.length - a.logs.length);
  else if (sort.value === "quick")
    list.sort((a, b) => (a.minutes || 999999) - (b.minutes || 999999));
  else if (sort.value === "name")
    list.sort((a, b) => a.name.localeCompare(b.name, "zh"));
  return list;
});

const categoryCounts = computed(() => {
  const map = new Map<string, number>();
  for (const e of entries.value) {
    if (!e.category) continue;
    map.set(e.category, (map.get(e.category) || 0) + 1);
  }
  const ordered = [
    ...recipeCategories.filter((c) => map.has(c)),
    ...[...map.keys()].filter((c) => !recipeCategories.includes(c)),
  ];
  return ordered.map((name) => ({ name, count: map.get(name) || 0 }));
});

const favoriteCount = computed(
  () => entries.value.filter((x) => x.favorite).length,
);

const quickCount = computed(
  () => entries.value.filter((x) => x.minutes > 0 && x.minutes <= 30).length,
);

const cookCount = computed(() =>
  entries.value.reduce((n, x) => n + x.logs.length, 0),
);

const hasActiveFilter = computed(
  () =>
    Boolean(q.value.trim()) ||
    category.value !== "全部" ||
    favorite.value ||
    quickOnly.value,
);

const activeHeading = computed(() => {
  if (category.value !== "全部") return category.value;
  if (favorite.value && quickOnly.value) return "快手拿手菜";
  if (favorite.value) return "拿手好菜";
  if (quickOnly.value) return "30 分钟快手";
  return "全部菜谱";
});

const currentSortLabel = computed(
  () => SORT_OPTIONS.find((o) => o.value === sort.value)?.label || "最近更新",
);

const pickedRecipe = computed(() => {
  if (!pickerRecipeId.value) return null;
  return entries.value.find((e) => e.id === pickerRecipeId.value) || null;
});

const pickedQuote = computed(() => {
  const r = pickedRecipe.value;
  if (!r) return "";
  const sortedLogs = [...r.logs]
    .filter((l) => l.note.trim())
    .sort((a, b) => b.date.localeCompare(a.date));
  if (sortedLogs.length) return sortedLogs[0].note.trim();
  if (r.notes.trim()) return r.notes.trim();
  if (r.ingredients.length) {
    return (
      "主要食材：" +
      r.ingredients
        .slice(0, 5)
        .map((i) => i.name)
        .join("、")
    );
  }
  return "好味道，值得今天再做一次。";
});

function clearFilters() {
  q.value = "";
  category.value = "全部";
  favorite.value = false;
  quickOnly.value = false;
}

function selectCategory(name: string) {
  category.value = category.value === name ? "全部" : name;
}

function setSort(value: SortKey) {
  sort.value = value;
  sortOpen.value = false;
}

// Optimistic, non-blocking per-item favorite toggle
async function toggleFavorite(e: Entry) {
  if (pendingFavIds.value.has(e.id)) return;
  const previousFav = e.favorite;
  const nextFav = !previousFav;

  const nextSet = new Set(pendingFavIds.value);
  nextSet.add(e.id);
  pendingFavIds.value = nextSet;

  entries.value = entries.value.map((x) =>
    x.id === e.id ? { ...x, favorite: nextFav } : x,
  );
  justLikedId.value = e.id;
  clearTimeout(likePopTimer);
  likePopTimer = setTimeout(() => {
    justLikedId.value = "";
  }, 300);

  try {
    const saved = await write(e.id, {
      revision: e.revision,
      action: "favorite",
      favorite: nextFav,
    });
    entries.value = entries.value.map((x) => (x.id === e.id ? saved : x));
    notify(saved.favorite ? "已加入拿手好菜" : "已取消收藏");
  } catch (err) {
    entries.value = entries.value.map((x) =>
      x.id === e.id ? { ...x, favorite: previousFav } : x,
    );
    notify((err as Error).message);
  } finally {
    const cleared = new Set(pendingFavIds.value);
    cleared.delete(e.id);
    pendingFavIds.value = cleared;
  }
}

function rollRandom() {
  const pool = filtered.value.length ? filtered.value : entries.value;
  if (!pool.length) return;
  const candidates =
    pool.length > 1 ? pool.filter((x) => x.id !== pickerRecipeId.value) : pool;
  const picked = candidates[Math.floor(Math.random() * candidates.length)];
  pickerRecipeId.value = picked.id;
  pickerRollKey.value++;
}

function openPicker() {
  if (!entries.value.length) return;
  rollRandom();
  pickerOpen.value = true;
}

function goPicked() {
  if (!pickedRecipe.value) return;
  const target = "/recipes/" + pickedRecipe.value.id;
  pickerOpen.value = false;
  router.push(target);
}
</script>

<template>
  <div class="workbench">
    <!-- Desktop Left Directory Sidebar -->
    <aside class="wb-sidebar" aria-label="菜谱目录">
      <div class="wb-sidebar-top">
        <RouterLink to="/" class="wb-brand" @click="clearFilters">
          <img :src="base + 'recipebox.svg'" alt="" />
          <div>
            <div class="wb-brand-name">RecipeBox</div>
            <div class="wb-brand-meta rb-num">
              {{ entries.length }} 道菜 · {{ cookCount }} 次下厨
            </div>
          </div>
        </RouterLink>

        <nav class="wb-space-switch" aria-label="主导航">
          <RouterLink to="/" class="wb-space-link active">
            <Icon name="book" :size="15" />菜谱
          </RouterLink>
          <RouterLink to="/pantry" class="wb-space-link">
            <Icon name="box" :size="15" />常备
          </RouterLink>
        </nav>

        <div>
          <div class="wb-section-label">快捷视图</div>
          <div class="wb-nav-list">
            <button
              type="button"
              class="wb-nav-item"
              :class="{
                active: !favorite && !quickOnly && category === '全部',
              }"
              @click="clearFilters"
            >
              <span class="wb-nav-item-label">
                <Icon name="book" :size="15" />全部菜谱
              </span>
              <span class="wb-nav-count rb-num">{{ entries.length }}</span>
            </button>
            <button
              type="button"
              class="wb-nav-item"
              :class="{ 'active-red': favorite }"
              :aria-pressed="favorite"
              @click="favorite = !favorite"
            >
              <span class="wb-nav-item-label">
                <Icon name="heart" :size="15" />拿手好菜
              </span>
              <span class="wb-nav-count rb-num">{{ favoriteCount }}</span>
            </button>
            <button
              type="button"
              class="wb-nav-item"
              :class="{ 'active-sage': quickOnly }"
              :aria-pressed="quickOnly"
              @click="quickOnly = !quickOnly"
            >
              <span class="wb-nav-item-label">
                <Icon name="clock" :size="15" />30 分钟快手
              </span>
              <span class="wb-nav-count rb-num">{{ quickCount }}</span>
            </button>
          </div>
        </div>

        <div v-if="categoryCounts.length">
          <div class="wb-section-label">菜谱分类</div>
          <div class="wb-nav-list" aria-label="菜谱分类">
            <button
              v-for="item in categoryCounts"
              :key="item.name"
              type="button"
              class="wb-nav-item"
              :class="{ 'active-red': category === item.name }"
              :aria-pressed="category === item.name"
              @click="selectCategory(item.name)"
            >
              <span class="wb-nav-item-label">{{ item.name }}</span>
              <span class="wb-nav-count rb-num">{{ item.count }}</span>
            </button>
          </div>
        </div>
      </div>

      <div class="wb-sidebar-footer">
        <RouterLink to="/trash" class="wb-utility-link">
          <Icon name="trash" :size="15" />回收站
        </RouterLink>
        <a :href="base + 'api/export'" class="wb-utility-link">
          <Icon name="download" :size="15" />导出备份 ZIP
        </a>
      </div>
    </aside>

    <!-- Main Workbench Canvas -->
    <div class="wb-main">
      <!-- Mobile Compact Sticky Header -->
      <header class="wb-mobile-header">
        <div class="wb-mobile-top">
          <RouterLink to="/" class="wb-mobile-brand" @click="clearFilters">
            <img :src="base + 'recipebox.svg'" alt="" />
            <span>RecipeBox</span>
          </RouterLink>
          <div class="wb-mobile-top-actions">
            <button
              type="button"
              class="wb-shuffle-pill"
              :disabled="!entries.length"
              @click="openPicker"
            >
              <Icon name="shuffle" :size="15" />抽一道
            </button>
            <button
              type="button"
              class="icon-btn"
              aria-label="更多功能"
              :aria-expanded="moreSheetOpen"
              @click="moreSheetOpen = true"
            >
              <Icon name="more" :size="20" />
            </button>
          </div>
        </div>

        <div class="wb-mobile-search-row">
          <label class="wb-search">
            <Icon name="search" :size="16" />
            <input
              ref="mobileSearchInput"
              v-model="q"
              placeholder="搜菜名、食材或标签…"
              aria-label="搜索菜谱"
              @beforeinput="onSearchBeforeInput"
            />
            <button
              v-if="q"
              type="button"
              class="icon-btn wb-search-clear"
              aria-label="清空搜索"
              @click="q = ''"
            >
              <Icon name="close" :size="16" />
            </button>
          </label>
          <button
            type="button"
            class="wb-mobile-view-btn"
            :aria-label="
              viewMode === 'grid' ? '切换为列表视图' : '切换为卡片视图'
            "
            @click="viewMode = viewMode === 'grid' ? 'list' : 'grid'"
          >
            <Icon :name="viewMode === 'grid' ? 'list' : 'grid'" :size="18" />
          </button>
        </div>
      </header>

      <!-- Desktop Sticky Command Bar -->
      <header class="wb-command-bar">
        <label class="wb-search">
          <Icon name="search" :size="17" />
          <input
            ref="desktopSearchInput"
            v-model="q"
            placeholder="搜菜名、食材、标签或心得…"
            aria-label="搜索菜谱"
            @beforeinput="onSearchBeforeInput"
          />
          <button
            v-if="q"
            type="button"
            class="icon-btn wb-search-clear"
            aria-label="清空搜索"
            @click="q = ''"
          >
            <Icon name="close" :size="16" />
          </button>
          <span v-else class="wb-search-kbd" aria-hidden="true">/</span>
        </label>

        <div ref="sortWrapDesktop" class="wb-sort-wrap">
          <button
            type="button"
            class="wb-sort-trigger"
            aria-label="菜谱排序"
            :aria-expanded="sortOpen"
            @click.stop="sortOpen = !sortOpen"
          >
            <span>{{ currentSortLabel }}</span>
            <Icon name="down" :size="15" />
          </button>
          <div v-if="sortOpen" class="wb-sort-menu" role="menu">
            <button
              v-for="opt in SORT_OPTIONS"
              :key="opt.value"
              type="button"
              class="wb-sort-option"
              :class="{ active: sort === opt.value }"
              role="menuitemradio"
              :aria-checked="sort === opt.value"
              @click="setSort(opt.value)"
            >
              <span>{{ opt.label }}</span>
              <Icon v-if="sort === opt.value" name="check" :size="15" />
            </button>
          </div>
        </div>

        <div class="wb-view-switch" role="group" aria-label="视图切换">
          <button
            type="button"
            class="wb-view-btn"
            :class="{ active: viewMode === 'grid' }"
            aria-label="卡片视图"
            :aria-pressed="viewMode === 'grid'"
            @click="viewMode = 'grid'"
          >
            <Icon name="grid" :size="16" />
          </button>
          <button
            type="button"
            class="wb-view-btn"
            :class="{ active: viewMode === 'list' }"
            aria-label="列表视图"
            :aria-pressed="viewMode === 'list'"
            @click="viewMode = 'list'"
          >
            <Icon name="list" :size="16" />
          </button>
        </div>

        <button
          type="button"
          class="btn secondary"
          :disabled="!entries.length"
          @click="openPicker"
        >
          <Icon name="shuffle" :size="16" />今天吃什么
        </button>

        <RouterLink to="/new" class="btn primary">
          <Icon name="plus" :size="16" />记一道新菜
        </RouterLink>
      </header>

      <!-- Main Content -->
      <div class="wb-content">
        <!-- Mobile Horizontal Scroll Filter Strip -->
        <div
          v-if="entries.length"
          class="wb-mobile-filters"
          aria-label="快捷筛选与分类"
        >
          <button
            type="button"
            class="wb-mchip"
            :class="{ active: !favorite && !quickOnly && category === '全部' }"
            :aria-pressed="!favorite && !quickOnly && category === '全部'"
            @click="clearFilters"
          >
            全部 <span class="rb-num">{{ entries.length }}</span>
          </button>
          <button
            type="button"
            class="wb-mchip sage"
            :class="{ active: quickOnly }"
            :aria-pressed="quickOnly"
            @click="quickOnly = !quickOnly"
          >
            <Icon name="clock" :size="14" />30分快手
          </button>
          <button
            type="button"
            class="wb-mchip red"
            :class="{ active: favorite }"
            :aria-pressed="favorite"
            @click="favorite = !favorite"
          >
            <Icon name="heart" :size="14" />拿手好菜
          </button>
          <button
            v-for="item in categoryCounts"
            :key="item.name"
            type="button"
            class="wb-mchip"
            :class="{ active: category === item.name }"
            :aria-pressed="category === item.name"
            @click="selectCategory(item.name)"
          >
            {{ item.name }} <span class="rb-num">{{ item.count }}</span>
          </button>
        </div>

        <!-- Section Heading & Mobile Sort Trigger -->
        <div v-if="entries.length && !loading" class="wb-title-row">
          <div class="wb-title-left">
            <h1>{{ activeHeading }}</h1>
            <span class="wb-title-count rb-num"
              >共 {{ filtered.length }} 道</span
            >
            <button
              v-if="hasActiveFilter"
              type="button"
              class="text-btn wb-clear-btn"
              @click="clearFilters"
            >
              清除筛选
            </button>
          </div>

          <div ref="sortWrapMobile" class="wb-sort-wrap mobile-only-sort">
            <button
              type="button"
              class="wb-sort-trigger"
              aria-label="菜谱排序"
              :aria-expanded="sortOpen"
              @click.stop="sortOpen = !sortOpen"
            >
              <span>{{ currentSortLabel }}</span>
              <Icon name="down" :size="15" />
            </button>
            <div v-if="sortOpen" class="wb-sort-menu" role="menu">
              <button
                v-for="opt in SORT_OPTIONS"
                :key="opt.value"
                type="button"
                class="wb-sort-option"
                :class="{ active: sort === opt.value }"
                role="menuitemradio"
                :aria-checked="sort === opt.value"
                @click="setSort(opt.value)"
              >
                <span>{{ opt.label }}</span>
                <Icon v-if="sort === opt.value" name="check" :size="15" />
              </button>
            </div>
          </div>
        </div>

        <!-- Loading Skeletons -->
        <div v-if="loading" class="wb-grid" aria-label="正在翻开菜谱">
          <div v-for="n in 6" :key="n" class="wb-skeleton-card">
            <div class="wb-skel-block wb-skel-img" />
            <div class="wb-skel-body">
              <div class="wb-skel-block wb-skel-line" />
              <div class="wb-skel-block wb-skel-line short" />
            </div>
          </div>
        </div>

        <!-- Error State -->
        <div v-else-if="error" class="empty error" role="alert">
          <p>{{ error }}</p>
          <button type="button" class="btn secondary" @click="load">
            重新加载
          </button>
        </div>

        <!-- Zero Recipes: Warm Illustrated First-Visit Welcome -->
        <section v-else-if="!entries.length" class="wb-welcome">
          <div>
            <div class="wb-welcome-kicker"><span />THE FAMILY COOKBOOK</div>
            <h2>把喜欢的菜，<br /><em>一页页留住。</em></h2>
            <p>
              家的第一道菜，从这里开始。先写下菜名就能保存，照片、食材和下厨心得可以慢慢补齐。
            </p>
            <RouterLink to="/new" class="btn primary">
              <Icon name="plus" :size="17" />记录第一道菜
            </RouterLink>
          </div>
          <div class="wb-welcome-art">
            <img
              :src="base + 'kitchen.svg'"
              alt="餐盘、番茄与香草组成的厨房插画"
            />
          </div>
        </section>

        <!-- Filtered Empty State -->
        <div v-else-if="!filtered.length" class="empty">
          <div class="empty-icon"><Icon name="book" :size="36" /></div>
          <h3>没有找到符合条件的菜</h3>
          <p>试试换个食材关键词，或清除当前的分类与快捷筛选。</p>
          <button type="button" class="btn secondary" @click="clearFilters">
            清除筛选
          </button>
        </div>

        <!-- Card Grid View -->
        <div v-else-if="viewMode === 'grid'" class="wb-grid">
          <article
            v-for="e in filtered"
            :key="e.id"
            class="wb-card"
          >
            <RouterLink :to="'/recipes/' + e.id" class="wb-card-media">
              <template v-if="e.photoIds.length">
                <img
                  :src="media(e.photoIds[0], true)"
                  :alt="e.name"
                  loading="lazy"
                />
                <div class="wb-card-scrim" />
              </template>
              <div
                v-else
                class="wb-index-cover"
                :style="{
                  '--idx-bg': indexCardStyle(e.category).bg,
                  '--idx-accent': indexCardStyle(e.category).accent,
                }"
              >
                <div class="wb-index-bar" />
                <div class="wb-index-kicker">
                  {{ indexCardStyle(e.category).kicker }}
                </div>
                <div v-if="e.ingredients.length" class="wb-index-chips">
                  <span
                    v-for="ing in e.ingredients.slice(0, 4)"
                    :key="ing.name + ing.amount"
                    class="wb-index-chip"
                  >
                    {{ ing.name }}
                  </span>
                </div>
                <p v-else-if="e.notes" class="wb-index-note">
                  {{ e.notes }}
                </p>
                <span class="wb-index-watermark" aria-hidden="true">
                  <Icon
                    :name="
                      e.category === '素菜' || e.category === '凉菜'
                        ? 'leaf'
                        : 'book'
                    "
                    :size="42"
                  />
                </span>
              </div>

              <span class="wb-card-cat">{{ e.category || "家常菜" }}</span>
            </RouterLink>

            <button
              type="button"
              class="wb-heart-btn"
              :class="{ liked: e.favorite, pop: justLikedId === e.id }"
              :aria-label="(e.favorite ? '取消收藏 ' : '收藏 ') + e.name"
              :aria-pressed="e.favorite"
              :disabled="pendingFavIds.has(e.id)"
              @click="toggleFavorite(e)"
            >
              <span class="wb-heart-pill">
                <Icon name="heart" :size="17" />
              </span>
            </button>

            <RouterLink :to="'/recipes/' + e.id" class="wb-card-body">
              <h3 class="wb-card-title">{{ e.name }}</h3>
              <div v-if="e.tags.length" class="wb-card-tags">
                <span
                  v-for="tag in e.tags.slice(0, 4)"
                  :key="tag"
                  class="wb-card-tag"
                >
                  # {{ tag }}
                </span>
                <span v-if="e.tags.length > 4" class="wb-card-tag is-more rb-num">
                  +{{ e.tags.length - 4 }}
                </span>
              </div>
              <p v-else-if="e.ingredients.length || e.notes" class="wb-card-sub">
                {{
                  e.ingredients.length
                    ? e.ingredients
                        .slice(0, 4)
                        .map((x) => x.name)
                        .join(" · ")
                    : e.notes
                }}
              </p>
              <div class="wb-card-foot rb-num">
                <span>
                  <Icon name="clock" :size="14" />{{
                    e.minutes ? e.minutes + " 分钟" : "随心慢做"
                  }}
                </span>
                <span :class="{ 'wb-card-cooked-often': e.logs.length >= 5 }">
                  {{
                    e.logs.length ? "做过 " + e.logs.length + " 次" : "新收录"
                  }}
                </span>
              </div>
            </RouterLink>
          </article>
        </div>

        <!-- Compact List View -->
        <div v-else class="wb-list">
          <article
            v-for="e in filtered"
            :key="e.id"
            class="wb-list-row"
          >
            <RouterLink :to="'/recipes/' + e.id" class="wb-list-main">
              <div class="wb-list-thumb">
                <img
                  v-if="e.photoIds.length"
                  :src="media(e.photoIds[0], true)"
                  :alt="e.name"
                  loading="lazy"
                />
                <div
                  v-else
                  class="wb-list-thumb-idx"
                  :style="{
                    '--idx-bg': indexCardStyle(e.category).bg,
                    '--idx-accent': indexCardStyle(e.category).accent,
                  }"
                >
                  <Icon
                    :name="
                      e.category === '素菜' || e.category === '凉菜'
                        ? 'leaf'
                        : 'book'
                    "
                    :size="20"
                  />
                </div>
              </div>

              <div class="wb-list-info">
                <div class="wb-list-head">
                  <h3>{{ e.name }}</h3>
                  <span class="wb-list-cat">{{ e.category || "家常菜" }}</span>
                </div>
                <div v-if="e.tags.length" class="wb-list-tags">
                  <span
                    v-for="tag in e.tags.slice(0, 5)"
                    :key="tag"
                    class="wb-card-tag"
                  >
                    # {{ tag }}
                  </span>
                  <span v-if="e.tags.length > 5" class="wb-card-tag is-more rb-num">
                    +{{ e.tags.length - 5 }}
                  </span>
                </div>
                <p v-else-if="e.ingredients.length || e.notes" class="wb-list-sub">
                  {{
                    e.ingredients.length
                      ? e.ingredients
                          .slice(0, 5)
                          .map((x) => x.name)
                          .join(" · ")
                      : e.notes
                  }}
                </p>
              </div>

              <div class="wb-list-meta rb-num">
                <span>
                  <Icon name="clock" :size="14" />{{
                    e.minutes ? e.minutes + " 分钟" : "随心"
                  }}
                </span>
                <span>
                  {{
                    e.logs.length ? "做过 " + e.logs.length + " 次" : "新收录"
                  }}
                </span>
              </div>
            </RouterLink>

            <button
              type="button"
              class="wb-heart-btn wb-list-heart"
              :class="{ liked: e.favorite, pop: justLikedId === e.id }"
              :aria-label="(e.favorite ? '取消收藏 ' : '收藏 ') + e.name"
              :aria-pressed="e.favorite"
              :disabled="pendingFavIds.has(e.id)"
              @click="toggleFavorite(e)"
            >
              <span class="wb-heart-pill">
                <Icon name="heart" :size="18" />
              </span>
            </button>
          </article>
        </div>

        <footer class="page-footer">
          每一顿家常饭，都是值得珍藏的小日子。
        </footer>
      </div>
    </div>

    <!-- Interactive "今天吃什么" Picker Modal / Mobile Bottom Sheet -->
    <Modal
      v-if="pickerOpen && pickedRecipe"
      title="今天吃这道怎么样？"
      :subtitle="
        hasActiveFilter
          ? '从当前筛选出的 ' + filtered.length + ' 道菜中挑选'
          : '从全部 ' + entries.length + ' 道家常菜中挑选'
      "
      compact
      sheet
      @close="pickerOpen = false"
    >
      <div :key="pickerRollKey" class="picker-card">
        <div
          class="picker-media"
          :class="{ 'is-index': !pickedRecipe.photoIds.length }"
        >
          <img
            v-if="pickedRecipe.photoIds.length"
            :src="media(pickedRecipe.photoIds[0], true)"
            :alt="pickedRecipe.name"
          />
          <div
            v-else
            class="wb-index-cover"
            :style="{
              '--idx-bg': indexCardStyle(pickedRecipe.category).bg,
              '--idx-accent': indexCardStyle(pickedRecipe.category).accent,
            }"
          >
            <div class="wb-index-bar" />
            <div class="wb-index-kicker">
              {{ indexCardStyle(pickedRecipe.category).kicker }}
            </div>
            <div v-if="pickedRecipe.ingredients.length" class="wb-index-chips">
              <span
                v-for="ing in pickedRecipe.ingredients.slice(0, 6)"
                :key="ing.name + ing.amount"
                class="wb-index-chip"
              >
                {{ ing.name }}
              </span>
            </div>
            <span class="wb-index-watermark" aria-hidden="true">
              <Icon
                :name="
                  pickedRecipe.category === '素菜' ||
                  pickedRecipe.category === '凉菜'
                    ? 'leaf'
                    : 'book'
                "
                :size="42"
              />
            </span>
          </div>
        </div>

        <div class="picker-body">
          <div class="picker-head">
            <h3>{{ pickedRecipe.name }}</h3>
            <span class="picker-cat">{{
              pickedRecipe.category || "家常菜"
            }}</span>
          </div>
          <div class="picker-meta rb-num">
            <span>
              <Icon name="clock" :size="14" />{{
                pickedRecipe.minutes
                  ? pickedRecipe.minutes + " 分钟"
                  : "随心慢做"
              }}
            </span>
            <span>
              <Icon name="flame" :size="14" />{{
                pickedRecipe.logs.length
                  ? "做过 " + pickedRecipe.logs.length + " 次"
                  : "还没做过"
              }}
            </span>
          </div>
          <p class="picker-quote">{{ pickedQuote }}</p>
        </div>
      </div>

      <div class="picker-actions">
        <button
          type="button"
          class="btn secondary"
          :disabled="(filtered.length || entries.length) <= 1"
          @click="rollRandom"
        >
          <Icon name="shuffle" :size="16" />换一道看看
        </button>
        <button type="button" class="btn primary" @click="goPicked">
          就做这道<Icon name="arrowRight" :size="16" />
        </button>
      </div>
    </Modal>
  </div>
</template>
