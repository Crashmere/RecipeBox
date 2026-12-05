<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useRoute, useRouter } from "vue-router";
import { api, base, media, notify, write } from "../api";
import { indexCardStyle } from "../categoryStyle";
import {
  addDaysISO,
  pantryFreshnessInfo,
  SHELF_LIFE_PRESETS,
} from "../editorUtils";
import { loadOptions, syncOptionsFromRecord } from "../options";
import { lockBodyScroll, unlockBodyScroll } from "../scrollLock";
import { moreSheetOpen } from "../shell";
import {
  type Entry,
  expiryDays,
  pantryCategories,
  today,
} from "../types";
import Icon from "../components/Icon.vue";
import Modal from "../components/Modal.vue";
import OptionPills from "../components/OptionPills.vue";
import PantryRestockModal from "../components/PantryRestockModal.vue";
import PhotoLightbox, { type LightboxItem } from "../components/PhotoLightbox.vue";

type StatusFilter = "stock" | "expired" | "soon" | "empty" | "all";
type SortKey = "expiry" | "low" | "recent" | "name";

const SORT_OPTIONS: { value: SortKey; label: string }[] = [
  { value: "expiry", label: "到期优先" },
  { value: "low", label: "库存最少" },
  { value: "recent", label: "最近更新" },
  { value: "name", label: "名称排序" },
];

const VALID_STATUS: StatusFilter[] = ["stock", "expired", "soon", "empty", "all"];

const route = useRoute();
const router = useRouter();

const entries = ref<Entry[]>([]);
const trashCount = ref(0);
const loading = ref(true);
const error = ref("");
const operationError = ref("");

// URL-synchronized filters
const q = ref(typeof route.query.q === "string" ? route.query.q : "");
const statusFilter = ref<StatusFilter>(
  VALID_STATUS.includes(route.query.status as StatusFilter)
    ? (route.query.status as StatusFilter)
    : "stock",
);
const locationFilter = ref(
  typeof route.query.loc === "string" && route.query.loc ? route.query.loc : "全部",
);
const categoryFilter = ref(
  typeof route.query.cat === "string" && route.query.cat ? route.query.cat : "全部",
);
const sort = ref<SortKey>(
  SORT_OPTIONS.some((o) => o.value === route.query.sort)
    ? (route.query.sort as SortKey)
    : "expiry",
);

// Responsive viewport modes (>= 1200 docked, 761-1199 drawer, <= 760 sheet)
const isWideDesktop = ref(true);
const isMobile = ref(false);
let mqWide: MediaQueryList | null = null;
let mqMobile: MediaQueryList | null = null;

// Interactive state
const selectedId = ref("");
const inspectorOpen = ref(false);
const sortOpen = ref(false);
const sortWrapDesktop = ref<HTMLElement>();
const sortWrapMobile = ref<HTMLElement>();
const desktopSearchInput = ref<HTMLInputElement>();
const mobileSearchInput = ref<HTMLInputElement>();

const pendingIds = ref<Set<string>>(new Set());
const restocking = ref<Entry | null>(null);
const deleting = ref<Entry | null>(null);
const lightboxItems = ref<LightboxItem[]>([]);
const lightboxIndex = ref(0);
const lightboxOpen = ref(false);

let fetchAbort: AbortController | null = null;
let inspectorScrollLocked = false;

function syncViewport() {
  isWideDesktop.value = mqWide ? mqWide.matches : window.innerWidth >= 1200;
  isMobile.value = mqMobile ? mqMobile.matches : window.innerWidth <= 760;
  if (isWideDesktop.value && inspectorOpen.value) {
    inspectorOpen.value = false;
  }
}

watch(
  () => inspectorOpen.value && !isWideDesktop.value,
  (locked) => {
    if (locked && !inspectorScrollLocked) {
      lockBodyScroll();
      inspectorScrollLocked = true;
    } else if (!locked && inspectorScrollLocked) {
      unlockBodyScroll();
      inspectorScrollLocked = false;
    }
  },
);

async function load() {
  fetchAbort?.abort();
  fetchAbort = new AbortController();
  error.value = "";
  loading.value = true;
  try {
    const [activeAll, trashAll] = await Promise.all([
      api<Entry[]>("records", { signal: fetchAbort.signal }),
      api<Entry[]>("records?trash=1", { signal: fetchAbort.signal }).catch(
        () => [] as Entry[],
      ),
      loadOptions().catch(() => null),
    ]);
    entries.value = activeAll.filter((x) => x.kind === "pantry");
    trashCount.value = trashAll.length;
    if (!selectedId.value && filtered.value.length) {
      selectedId.value = filtered.value[0].id;
    }
  } catch (e) {
    if (fetchAbort.signal.aborted) return;
    error.value = (e as Error).message;
  } finally {
    loading.value = false;
  }
}

// URL query sync via replaceState
watch(
  [q, statusFilter, locationFilter, categoryFilter, sort],
  () => {
    const nextQuery: Record<string, string> = {};
    if (q.value.trim()) nextQuery.q = q.value.trim();
    if (statusFilter.value !== "stock") nextQuery.status = statusFilter.value;
    if (locationFilter.value !== "全部") nextQuery.loc = locationFilter.value;
    if (categoryFilter.value !== "全部") nextQuery.cat = categoryFilter.value;
    if (sort.value !== "expiry") nextQuery.sort = sort.value;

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

// "/" shortcut & Esc dismissal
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
  if (e.key === "Escape") {
    if (sortOpen.value) {
      sortOpen.value = false;
      return;
    }
    if (
      inspectorOpen.value &&
      !isWideDesktop.value &&
      !restocking.value &&
      !deleting.value &&
      !lightboxOpen.value
    ) {
      inspectorOpen.value = false;
      return;
    }
  }
  if (
    e.key === "/" &&
    !e.metaKey &&
    !e.ctrlKey &&
    !e.altKey &&
    !restocking.value &&
    !deleting.value &&
    !lightboxOpen.value &&
    !moreSheetOpen.value
  ) {
    const tag = (document.activeElement as HTMLElement | null)?.tagName;
    if (tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT") return;
    const target = isMobile.value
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
  mqWide = window.matchMedia("(min-width: 1200px)");
  mqMobile = window.matchMedia("(max-width: 760px)");
  syncViewport();
  mqWide.addEventListener("change", syncViewport);
  mqMobile.addEventListener("change", syncViewport);
  load();
  window.addEventListener("keydown", onGlobalKeydown, true);
  document.addEventListener("click", onDocumentClick);
});

onBeforeUnmount(() => {
  fetchAbort?.abort();
  mqWide?.removeEventListener("change", syncViewport);
  mqMobile?.removeEventListener("change", syncViewport);
  clearTimeout(swallowTimer);
  window.removeEventListener("keydown", onGlobalKeydown, true);
  document.removeEventListener("click", onDocumentClick);
  if (inspectorScrollLocked) {
    unlockBodyScroll();
    inspectorScrollLocked = false;
  }
});

// Derived counts
const inStockEntries = computed(() => entries.value.filter((x) => x.quantity > 0));
const expiredEntries = computed(() =>
  inStockEntries.value.filter((x) => {
    const d = expiryDays(x.expiryDate);
    return d !== null && d < 0;
  }),
);
const soonEntries = computed(() =>
  inStockEntries.value.filter((x) => {
    const d = expiryDays(x.expiryDate);
    return d !== null && d <= 30;
  }),
);
const emptyEntries = computed(() => entries.value.filter((x) => x.quantity === 0));

const locationCounts = computed(() => {
  const map = new Map<string, number>();
  for (const e of inStockEntries.value) {
    const loc = e.location.trim();
    if (loc) map.set(loc, (map.get(loc) || 0) + 1);
  }
  return [...map.entries()]
    .sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0], "zh-CN"))
    .map(([name, count]) => ({ name, count }));
});

const categoryCounts = computed(() => {
  const map = new Map<string, number>();
  for (const e of entries.value) {
    if (!e.category) continue;
    map.set(e.category, (map.get(e.category) || 0) + 1);
  }
  const ordered = [
    ...pantryCategories.filter((c) => map.has(c)),
    ...[...map.keys()].filter((c) => !pantryCategories.includes(c)),
  ];
  return ordered.map((name) => ({ name, count: map.get(name) || 0 }));
});

const filtered = computed(() => {
  const query = q.value.trim().toLowerCase();
  const list = entries.value.filter((e) => {
    const d = expiryDays(e.expiryDate);
    if (statusFilter.value === "stock" && e.quantity <= 0) return false;
    if (statusFilter.value === "expired" && !(e.quantity > 0 && d !== null && d < 0))
      return false;
    if (statusFilter.value === "soon" && !(e.quantity > 0 && d !== null && d <= 30))
      return false;
    if (statusFilter.value === "empty" && e.quantity > 0) return false;
    if (locationFilter.value !== "全部" && e.location !== locationFilter.value)
      return false;
    if (categoryFilter.value !== "全部" && e.category !== categoryFilter.value)
      return false;
    if (!query) return true;
    return [e.name, e.category, e.location, e.notes]
      .join(" ")
      .toLowerCase()
      .includes(query);
  });

  if (sort.value === "low") {
    list.sort(
      (a, b) =>
        a.quantity - b.quantity ||
        (a.expiryDate || "9999").localeCompare(b.expiryDate || "9999"),
    );
  } else if (sort.value === "recent") {
    list.sort((a, b) => b.updatedAt.localeCompare(a.updatedAt));
  } else if (sort.value === "name") {
    list.sort((a, b) => a.name.localeCompare(b.name, "zh-CN"));
  } else {
    list.sort(
      (a, b) =>
        (a.quantity === 0 ? 1 : 0) - (b.quantity === 0 ? 1 : 0) ||
        (a.expiryDate || "9999").localeCompare(b.expiryDate || "9999"),
    );
  }
  return list;
});

// Keep wide-desktop inspector pointed at a valid item
const selectedEntry = computed(() => {
  const direct = entries.value.find((e) => e.id === selectedId.value);
  if (direct) return direct;
  return filtered.value[0] || entries.value[0] || null;
});

watch(filtered, (list) => {
  if (!list.length) return;
  if (!list.some((x) => x.id === selectedId.value)) {
    selectedId.value = list[0].id;
  }
});

const hasActiveFilter = computed(
  () =>
    Boolean(q.value.trim()) ||
    statusFilter.value !== "stock" ||
    locationFilter.value !== "全部" ||
    categoryFilter.value !== "全部",
);

const activeHeading = computed(() => {
  if (locationFilter.value !== "全部") return locationFilter.value;
  if (categoryFilter.value !== "全部") return categoryFilter.value;
  if (statusFilter.value === "expired") return "已过期 · 请检查";
  if (statusFilter.value === "soon") return "优先吃这些";
  if (statusFilter.value === "empty") return "已经吃完 · 待补货";
  if (statusFilter.value === "all") return "全部常备食品";
  return "在库常备食品";
});

const currentSortLabel = computed(
  () => SORT_OPTIONS.find((o) => o.value === sort.value)?.label || "到期优先",
);

function freshnessBar(e: Entry): {
  tone: "danger" | "amber" | "sage" | "muted";
  pct: number;
  short: string;
} {
  if (e.quantity <= 0) {
    return { tone: "muted", pct: 0, short: "已吃完" };
  }
  const d = expiryDays(e.expiryDate);
  if (d === null) {
    return { tone: "muted", pct: 62, short: "未设到期日" };
  }
  if (d < 0) {
    return { tone: "danger", pct: 100, short: `已过期 ${-d} 天` };
  }
  if (d === 0) {
    return { tone: "danger", pct: 92, short: "今天到期" };
  }
  if (d <= 7) {
    return { tone: "amber", pct: 78, short: `剩 ${d} 天` };
  }
  if (d <= 30) {
    return { tone: "amber", pct: 52, short: `剩 ${d} 天` };
  }
  const pct = Math.max(12, Math.min(40, Math.round(1200 / Math.max(31, d))));
  return { tone: "sage", pct, short: `剩 ${d} 天` };
}

function setStatus(next: StatusFilter) {
  statusFilter.value =
    statusFilter.value === next && next !== "stock" ? "stock" : next;
}

function selectLocation(name: string) {
  locationFilter.value = locationFilter.value === name ? "全部" : name;
}

function selectCategory(name: string) {
  categoryFilter.value = categoryFilter.value === name ? "全部" : name;
}

function clearFilters() {
  q.value = "";
  statusFilter.value = "stock";
  locationFilter.value = "全部";
  categoryFilter.value = "全部";
}

function setSort(value: SortKey) {
  sort.value = value;
  sortOpen.value = false;
}

function openInspector(e: Entry) {
  selectedId.value = e.id;
  if (!isWideDesktop.value) {
    inspectorOpen.value = true;
  }
}

function openLightbox(e: Entry, startIndex = 0) {
  if (!e.photoIds.length) return;
  lightboxItems.value = e.photoIds.map((pid) => ({
    url: media(pid, false),
    thumbUrl: media(pid, true),
    caption: `${e.name}${e.location ? " · " + e.location : ""}`,
  }));
  lightboxIndex.value = startIndex;
  lightboxOpen.value = true;
}

function setPending(id: string, on: boolean) {
  const next = new Set(pendingIds.value);
  if (on) next.add(id);
  else next.delete(id);
  pendingIds.value = next;
}

function replaceEntry(saved: Entry) {
  entries.value = entries.value.map((x) => (x.id === saved.id ? saved : x));
}

async function consumeOne(e: Entry) {
  if (pendingIds.value.has(e.id) || e.quantity <= 0) return;
  const previousQty = e.quantity;
  setPending(e.id, true);

  // Optimistic update
  replaceEntry({ ...e, quantity: previousQty - 1 });
  try {
    const saved = await write(e.id, {
      revision: e.revision,
      action: "consume",
    });
    replaceEntry(saved);
    const unit = saved.unit || "份";
    const msg = saved.quantity
      ? `已吃掉 1 ${unit}「${saved.name}」，还剩 ${saved.quantity} ${unit}`
      : `「${saved.name}」吃完啦，已转入待补货`;
    notify(msg, {
      label: "撤销",
      onClick: () => undoToQuantity(saved, previousQty, `已撤销，恢复为 ${previousQty} ${unit}`),
    });
  } catch (err) {
    replaceEntry(e);
    notify((err as Error).message);
  } finally {
    setPending(e.id, false);
  }
}

async function undoToQuantity(target: Entry, previousQty: number, toastText: string) {
  const current = entries.value.find((x) => x.id === target.id) || target;
  if (pendingIds.value.has(current.id)) return;
  setPending(current.id, true);
  try {
    const saved = await write(current.id, {
      revision: current.revision,
      action: "pantry_adjust",
      pantry: { quantity: previousQty },
    });
    replaceEntry(saved);
    notify(toastText);
  } catch (err) {
    notify((err as Error).message);
  } finally {
    setPending(current.id, false);
  }
}

async function submitRestock(payload: {
  delta: number;
  expiryDate?: string;
  purchaseDate?: string;
}) {
  const target = restocking.value;
  if (!target || pendingIds.value.has(target.id)) return;
  const prevQty = target.quantity;
  const prevExpiry = target.expiryDate;
  const prevPurchase = target.purchaseDate;
  const unit = target.unit || "份";

  setPending(target.id, true);
  try {
    const saved = await write(target.id, {
      revision: target.revision,
      action: "pantry_adjust",
      pantry: {
        quantityDelta: payload.delta,
        ...(payload.expiryDate !== undefined
          ? { expiryDate: payload.expiryDate }
          : {}),
        ...(payload.purchaseDate !== undefined
          ? { purchaseDate: payload.purchaseDate }
          : {}),
      },
    });
    replaceEntry(saved);
    restocking.value = null;
    notify(`已补货 +${payload.delta} ${unit}「${saved.name}」`, {
      label: "撤销",
      onClick: () =>
        undoPatch(
          saved,
          {
            quantity: prevQty,
            expiryDate: prevExpiry,
            purchaseDate: prevPurchase,
          },
          "已撤销本次补货",
        ),
    });
  } catch (err) {
    notify((err as Error).message);
  } finally {
    setPending(target.id, false);
  }
}

async function undoPatch(
  target: Entry,
  pantry: {
    quantity?: number;
    category?: string;
    location?: string;
    expiryDate?: string;
    purchaseDate?: string;
  },
  toastText: string,
) {
  const current = entries.value.find((x) => x.id === target.id) || target;
  if (pendingIds.value.has(current.id)) return;
  setPending(current.id, true);
  try {
    const saved = await write(current.id, {
      revision: current.revision,
      action: "pantry_adjust",
      pantry,
    });
    replaceEntry(saved);
    syncOptionsFromRecord(saved);
    notify(toastText);
  } catch (err) {
    notify((err as Error).message);
  } finally {
    setPending(current.id, false);
  }
}

async function changeCategory(e: Entry, nextCat: string) {
  if (pendingIds.value.has(e.id) || e.category === nextCat) return;
  const prevCat = e.category;
  setPending(e.id, true);
  replaceEntry({ ...e, category: nextCat });
  try {
    const saved = await write(e.id, {
      revision: e.revision,
      action: "pantry_adjust",
      pantry: { category: nextCat },
    });
    replaceEntry(saved);
    syncOptionsFromRecord(saved);
    notify(`已归类为「${nextCat || "未分类"}」`, {
      label: "撤销",
      onClick: () =>
        undoPatch(saved, { category: prevCat }, `已恢复分类「${prevCat || "未分类"}」`),
    });
  } catch (err) {
    replaceEntry(e);
    notify((err as Error).message);
  } finally {
    setPending(e.id, false);
  }
}

async function moveLocation(e: Entry, nextLoc: string) {
  if (pendingIds.value.has(e.id) || e.location === nextLoc) return;
  const prevLoc = e.location;
  setPending(e.id, true);
  replaceEntry({ ...e, location: nextLoc });
  try {
    const saved = await write(e.id, {
      revision: e.revision,
      action: "pantry_adjust",
      pantry: { location: nextLoc },
    });
    replaceEntry(saved);
    syncOptionsFromRecord(saved);
    notify(nextLoc ? `已移至「${nextLoc}」` : "已清空存放位置", {
      label: "撤销",
      onClick: () =>
        undoPatch(saved, { location: prevLoc }, `已恢复位置「${prevLoc || "未设置"}」`),
    });
  } catch (err) {
    replaceEntry(e);
    notify((err as Error).message);
  } finally {
    setPending(e.id, false);
  }
}

async function applyExpiryPreset(e: Entry, days: number) {
  if (pendingIds.value.has(e.id)) return;
  const prevExpiry = e.expiryDate;
  const prevPurchase = e.purchaseDate;
  const nextExpiry = addDaysISO(today(), days);
  const patch: { expiryDate: string; purchaseDate?: string } = {
    expiryDate: nextExpiry,
  };
  if (e.purchaseDate && nextExpiry < e.purchaseDate) {
    patch.purchaseDate = today();
  }
  setPending(e.id, true);
  try {
    const saved = await write(e.id, {
      revision: e.revision,
      action: "pantry_adjust",
      pantry: patch,
    });
    replaceEntry(saved);
    notify(`到期日已更新为 ${nextExpiry}`, {
      label: "撤销",
      onClick: () =>
        undoPatch(
          saved,
          { expiryDate: prevExpiry, purchaseDate: prevPurchase },
          "已恢复原到期日",
        ),
    });
  } catch (err) {
    notify((err as Error).message);
  } finally {
    setPending(e.id, false);
  }
}

async function confirmDelete(e: Entry) {
  if (pendingIds.value.has(e.id)) return;
  setPending(e.id, true);
  operationError.value = "";
  try {
    const saved = await write(e.id, { revision: e.revision, action: "delete" });
    entries.value = entries.value.filter((x) => x.id !== e.id);
    trashCount.value += 1;
    deleting.value = null;
    if (selectedId.value === e.id) {
      inspectorOpen.value = false;
      selectedId.value = filtered.value[0]?.id || "";
    }
    notify(`已将「${saved.name}」移入回收站`, {
      label: "撤销",
      onClick: () => undoDelete(saved),
    });
  } catch (err) {
    operationError.value = (err as Error).message;
    notify(operationError.value);
  } finally {
    setPending(e.id, false);
  }
}

async function undoDelete(deleted: Entry) {
  try {
    const restored = await write(deleted.id, {
      revision: deleted.revision,
      action: "restore",
    });
    entries.value = [restored, ...entries.value];
    trashCount.value = Math.max(0, trashCount.value - 1);
    selectedId.value = restored.id;
    notify(`已撤回删除「${restored.name}」`);
  } catch (err) {
    notify((err as Error).message);
  }
}
</script>

<template>
  <div class="workbench pr-workbench">
    <!-- Desktop Left Directory Sidebar -->
    <aside class="wb-sidebar" aria-label="常备食品目录">
      <div class="wb-sidebar-top">
        <RouterLink to="/" class="wb-brand">
          <img :src="base + 'recipebox.svg'" alt="" />
          <div>
            <div class="wb-brand-name">RecipeBox</div>
            <div class="wb-brand-meta rb-num">
              {{ inStockEntries.length }} 种在库 · {{ soonEntries.length }} 种优先吃
            </div>
          </div>
        </RouterLink>

        <nav class="wb-space-switch" aria-label="主导航">
          <RouterLink to="/" class="wb-space-link">
            <Icon name="book" :size="15" />菜谱
          </RouterLink>
          <RouterLink to="/pantry" class="wb-space-link active">
            <Icon name="box" :size="15" />常备
          </RouterLink>
        </nav>

        <div>
          <div class="wb-section-label">库存视图</div>
          <div class="wb-nav-list">
            <button
              type="button"
              class="wb-nav-item"
              :class="{
                active:
                  statusFilter === 'stock' &&
                  locationFilter === '全部' &&
                  categoryFilter === '全部',
              }"
              @click="clearFilters"
            >
              <span class="wb-nav-item-label">
                <Icon name="box" :size="15" />在库食品
              </span>
              <span class="wb-nav-count rb-num">{{ inStockEntries.length }}</span>
            </button>
            <button
              type="button"
              class="wb-nav-item"
              :class="{
                'active-amber':
                  statusFilter === 'soon' || statusFilter === 'expired',
              }"
              :aria-pressed="
                statusFilter === 'soon' || statusFilter === 'expired'
              "
              @click="setStatus('soon')"
            >
              <span class="wb-nav-item-label">
                <Icon name="clock" :size="15" />优先吃这些
              </span>
              <span class="wb-nav-count rb-num">{{ soonEntries.length }}</span>
            </button>
            <button
              type="button"
              class="wb-nav-item"
              :class="{ 'active-red': statusFilter === 'empty' }"
              :aria-pressed="statusFilter === 'empty'"
              @click="setStatus('empty')"
            >
              <span class="wb-nav-item-label">
                <Icon name="minus" :size="15" />已经吃完
              </span>
              <span class="wb-nav-count rb-num">{{ emptyEntries.length }}</span>
            </button>
            <button
              type="button"
              class="wb-nav-item"
              :class="{ active: statusFilter === 'all' }"
              :aria-pressed="statusFilter === 'all'"
              @click="setStatus('all')"
            >
              <span class="wb-nav-item-label">全部记录</span>
              <span class="wb-nav-count rb-num">{{ entries.length }}</span>
            </button>
          </div>
        </div>

        <div v-if="locationCounts.length">
          <div class="wb-section-label">存放位置</div>
          <div class="wb-nav-list" aria-label="存放位置">
            <button
              v-for="item in locationCounts"
              :key="item.name"
              type="button"
              class="wb-nav-item"
              :class="{ 'active-red': locationFilter === item.name }"
              :aria-pressed="locationFilter === item.name"
              @click="selectLocation(item.name)"
            >
              <span class="wb-nav-item-label">
                <Icon name="pin" :size="14" />{{ item.name }}
              </span>
              <span class="wb-nav-count rb-num">{{ item.count }}</span>
            </button>
          </div>
        </div>

        <div v-if="categoryCounts.length">
          <div class="wb-section-label">食品分类</div>
          <div class="wb-nav-list" aria-label="食品分类">
            <button
              v-for="item in categoryCounts"
              :key="item.name"
              type="button"
              class="wb-nav-item"
              :class="{ 'active-red': categoryFilter === item.name }"
              :aria-pressed="categoryFilter === item.name"
              @click="selectCategory(item.name)"
            >
              <span class="wb-nav-item-label">{{ item.name }}</span>
              <span class="wb-nav-count rb-num">{{ item.count }}</span>
            </button>
          </div>
        </div>
      </div>

      <div class="wb-sidebar-footer">
        <RouterLink to="/trash" class="wb-utility-link pr-utility-trash">
          <span class="wb-nav-item-label">
            <Icon name="trash" :size="15" />回收站
          </span>
          <span v-if="trashCount" class="pr-trash-badge rb-num">
            {{ trashCount }}
          </span>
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
          <RouterLink to="/" class="wb-mobile-brand">
            <img :src="base + 'recipebox.svg'" alt="" />
            <span>RecipeBox</span>
          </RouterLink>
          <div class="wb-mobile-top-actions">
            <RouterLink to="/trash" class="pr-mobile-trash-pill">
              <Icon name="trash" :size="15" />
              <span>回收站</span>
              <span v-if="trashCount" class="rb-num">({{ trashCount }})</span>
            </RouterLink>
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
              placeholder="搜食品、存放位置或分类…"
              aria-label="搜索食品"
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
        </div>
      </header>

      <!-- Desktop Sticky Command Bar -->
      <header class="wb-command-bar">
        <label class="wb-search">
          <Icon name="search" :size="17" />
          <input
            ref="desktopSearchInput"
            v-model="q"
            placeholder="搜食品名称、存放位置、分类或备注…"
            aria-label="搜索食品"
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
            aria-label="食品排序"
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

        <RouterLink to="/pantry/new" class="btn primary">
          <Icon name="plus" :size="16" />添加食品
        </RouterLink>
      </header>

      <!-- Workspace Split: Timeline List + Docked/Drawer Inspector -->
      <div class="pr-split">
        <div class="pr-list-pane">
          <!-- Mobile Horizontal Scroll Filter Strip -->
          <div
            v-if="entries.length"
            class="wb-mobile-filters"
            aria-label="状态与位置筛选"
          >
            <button
              type="button"
              class="wb-mchip"
              :class="{ active: statusFilter === 'stock' }"
              :aria-pressed="statusFilter === 'stock'"
              @click="setStatus('stock')"
            >
              在库 <span class="rb-num">{{ inStockEntries.length }}</span>
            </button>
            <button
              type="button"
              class="wb-mchip red"
              :class="{ active: statusFilter === 'expired' }"
              :aria-pressed="statusFilter === 'expired'"
              @click="setStatus('expired')"
            >
              已过期 <span class="rb-num">{{ expiredEntries.length }}</span>
            </button>
            <button
              type="button"
              class="wb-mchip pr-mchip-amber"
              :class="{ active: statusFilter === 'soon' }"
              :aria-pressed="statusFilter === 'soon'"
              @click="setStatus('soon')"
            >
              30天内 <span class="rb-num">{{ soonEntries.length }}</span>
            </button>
            <button
              type="button"
              class="wb-mchip"
              :class="{ active: statusFilter === 'empty' }"
              :aria-pressed="statusFilter === 'empty'"
              @click="setStatus('empty')"
            >
              已吃完 <span class="rb-num">{{ emptyEntries.length }}</span>
            </button>
            <button
              type="button"
              class="wb-mchip"
              :class="{ active: statusFilter === 'all' }"
              :aria-pressed="statusFilter === 'all'"
              @click="setStatus('all')"
            >
              全部
            </button>
            <button
              v-for="loc in locationCounts"
              :key="'loc:' + loc.name"
              type="button"
              class="wb-mchip"
              :class="{ active: locationFilter === loc.name }"
              :aria-pressed="locationFilter === loc.name"
              @click="selectLocation(loc.name)"
            >
              <Icon name="pin" :size="13" />{{ loc.name }}
            </button>
            <button
              v-for="cat in categoryCounts"
              :key="'cat:' + cat.name"
              type="button"
              class="wb-mchip sage"
              :class="{ active: categoryFilter === cat.name }"
              :aria-pressed="categoryFilter === cat.name"
              @click="selectCategory(cat.name)"
            >
              {{ cat.name }} <span class="rb-num">{{ cat.count }}</span>
            </button>
          </div>

          <!-- Desktop Urgency Status Tabs + Title Row -->
          <div v-if="entries.length && !loading" class="pr-head-block">
            <div class="pr-status-pills" role="tablist" aria-label="新鲜度状态">
              <button
                type="button"
                class="pr-status-pill"
                :class="{ active: statusFilter === 'stock' }"
                @click="setStatus('stock')"
              >
                <span>在库</span>
                <strong class="rb-num">{{ inStockEntries.length }}</strong>
              </button>
              <button
                type="button"
                class="pr-status-pill danger"
                :class="{
                  active: statusFilter === 'expired',
                  'has-alert': expiredEntries.length > 0,
                }"
                @click="setStatus('expired')"
              >
                <span>已过期</span>
                <strong class="rb-num">{{ expiredEntries.length }}</strong>
              </button>
              <button
                type="button"
                class="pr-status-pill amber"
                :class="{
                  active: statusFilter === 'soon',
                  'has-alert': soonEntries.length > 0,
                }"
                @click="setStatus('soon')"
              >
                <span>30 天内</span>
                <strong class="rb-num">{{ soonEntries.length }}</strong>
              </button>
              <button
                type="button"
                class="pr-status-pill"
                :class="{ active: statusFilter === 'empty' }"
                @click="setStatus('empty')"
              >
                <span>已吃完</span>
                <strong class="rb-num">{{ emptyEntries.length }}</strong>
              </button>
            </div>

            <div class="wb-title-row pr-title-row">
              <div class="wb-title-left">
                <h1>{{ activeHeading }}</h1>
                <span class="wb-title-count rb-num">共 {{ filtered.length }} 项</span>
                <button
                  v-if="hasActiveFilter"
                  type="button"
                  class="text-btn wb-clear-btn"
                  @click="clearFilters"
                >
                  清除筛选
                </button>
              </div>

              <div class="pr-title-right">
                <span class="pr-hint-text">
                  {{
                    isMobile
                      ? "点小窗看大图 · 点卡片盘点"
                      : "点左侧小窗看大图 · 点行原地盘点"
                  }}
                </span>
                <div ref="sortWrapMobile" class="wb-sort-wrap mobile-only-sort">
                  <button
                    type="button"
                    class="wb-sort-trigger"
                    aria-label="食品排序"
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
            </div>
          </div>

          <!-- Loading Skeletons -->
          <div v-if="loading" class="pr-rows" aria-label="正在打开食品柜">
            <div v-for="n in 5" :key="n" class="pr-skel-row">
              <div class="wb-skel-block pr-skel-thumb" />
              <div class="pr-skel-main">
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

          <!-- Zero Pantry Entries -->
          <section v-else-if="!entries.length" class="wb-welcome pr-welcome">
            <div>
              <div class="wb-welcome-kicker"><span />THE LITTLE PANTRY</div>
              <h2>把厨房的小储备，<br /><em>记清放在哪。</em></h2>
              <p>
                泡面、挂面、罐头、调味料……买过的记得吃，吃完的记得补，临期食品一眼就能挑出来。
              </p>
              <RouterLink to="/pantry/new" class="btn primary">
                <Icon name="plus" :size="17" />添加第一份食品
              </RouterLink>
            </div>
          </section>

          <!-- Filtered Empty State -->
          <div v-else-if="!filtered.length" class="empty">
            <div class="empty-icon"><Icon name="box" :size="36" /></div>
            <h3>这一格暂时空空的</h3>
            <p>试试换个存放位置或关键词，或清除当前筛选查看全部记录。</p>
            <button type="button" class="btn secondary" @click="clearFilters">
              查看在库食品
            </button>
          </div>

          <!-- Concept C: Freshness Timeline Rows with Left Photo Preview Window -->
          <div v-else class="pr-rows">
            <article
              v-for="e in filtered"
              :key="e.id"
              class="pr-row"
              :class="{
                selected: isWideDesktop && selectedEntry?.id === e.id,
                danger: freshnessBar(e).tone === 'danger',
              }"
              @click="openInspector(e)"
            >
              <div class="pr-row-main">
                <!-- Left Photo Preview Window -->
                <button
                  v-if="e.photoIds.length"
                  type="button"
                  class="pr-photo-win has-photo"
                  :aria-label="'预览 ' + e.name + ' 照片'"
                  @click.stop="openLightbox(e, 0)"
                >
                  <span
                    class="pr-win-bar"
                    :class="freshnessBar(e).tone"
                    aria-hidden="true"
                  />
                  <img
                    :src="media(e.photoIds[0], true)"
                    :alt="e.name"
                    loading="lazy"
                  />
                  <span class="pr-win-badge rb-num" aria-hidden="true">
                    <template v-if="e.photoIds.length > 1">
                      {{ e.photoIds.length }}张
                    </template>
                    <Icon v-else name="expand" :size="11" />
                  </span>
                </button>
                <div
                  v-else
                  class="pr-photo-win idx-card"
                  :style="{
                    '--idx-bg': indexCardStyle(e.category).bg,
                    '--idx-accent': indexCardStyle(e.category).accent,
                  }"
                  aria-hidden="true"
                >
                  <span
                    class="pr-win-bar"
                    :class="freshnessBar(e).tone"
                  />
                  <span class="pr-idx-kicker">
                    {{ indexCardStyle(e.category).kicker }}
                  </span>
                  <span class="pr-idx-loc">
                    {{ e.location || "未设位置" }}
                  </span>
                </div>

                <!-- Center Title + Freshness Timeline Bar -->
                <div class="pr-row-info">
                  <div class="pr-row-title-line">
                    <h3>{{ e.name }}</h3>
                    <span v-if="e.location" class="pr-loc-pill">
                      {{ e.location }}
                    </span>
                  </div>

                  <div class="pr-timeline-line">
                    <div class="pr-track" aria-hidden="true">
                      <div
                        class="pr-fill"
                        :class="freshnessBar(e).tone"
                        :style="{ width: freshnessBar(e).pct + '%' }"
                      />
                    </div>
                    <span
                      class="pr-fresh-label rb-num"
                      :class="freshnessBar(e).tone"
                    >
                      {{ freshnessBar(e).short }}
                    </span>
                  </div>
                </div>

                <!-- Mobile Top-Right Quantity Readout -->
                <div v-if="isMobile" class="pr-mobile-qty rb-num">
                  <strong :class="{ empty: e.quantity === 0 }">
                    {{ e.quantity }}
                  </strong>
                  <span>{{ e.unit || "份" }}</span>
                </div>

                <!-- Desktop Inline Stepper -->
                <div v-else class="pr-stepper" @click.stop>
                  <button
                    type="button"
                    class="pr-step-icon"
                    :aria-label="'吃掉一份 ' + e.name"
                    :disabled="pendingIds.has(e.id) || e.quantity === 0"
                    @click="consumeOne(e)"
                  >
                    <Icon name="minus" :size="16" />
                  </button>
                  <div class="pr-step-val rb-num">
                    <strong :class="{ empty: e.quantity === 0 }">
                      {{ e.quantity }}
                    </strong>
                    <span>{{ e.unit || "份" }}</span>
                  </div>
                  <button
                    type="button"
                    class="pr-step-icon add"
                    :aria-label="'补货 ' + e.name"
                    :disabled="pendingIds.has(e.id)"
                    @click="restocking = e"
                  >
                    <Icon name="plus" :size="16" />
                  </button>
                </div>
              </div>

              <!-- Mobile Ergonomic Action Strip -->
              <div v-if="isMobile" class="pr-mobile-actions" @click.stop>
                <button
                  type="button"
                  class="pr-mact-detail"
                  @click="openInspector(e)"
                >
                  盘点详情
                </button>
                <div class="pr-mact-group">
                  <button
                    type="button"
                    class="btn secondary pr-mact-btn"
                    :disabled="pendingIds.has(e.id) || e.quantity === 0"
                    @click="consumeOne(e)"
                  >
                    − 吃掉一{{ e.unit || "份" }}
                  </button>
                  <button
                    type="button"
                    class="btn primary pr-mact-btn"
                    :disabled="pendingIds.has(e.id)"
                    @click="restocking = e"
                  >
                    + 补货
                  </button>
                </div>
              </div>
            </article>
          </div>

          <footer v-if="entries.length" class="page-footer pr-footer">
            到期日是贴心提醒，食用前也记得检查包装与保存状况。
          </footer>
        </div>

        <!-- Backdrop for Drawer / Mobile Sheet Inspector -->
        <div
          v-if="selectedEntry && !isWideDesktop && inspectorOpen"
          class="pr-inspector-backdrop"
          @click="inspectorOpen = false"
        />

        <!-- Concept C Inspector Panel (Docked on >=1200, Drawer on 761-1199, Sheet on <=760) -->
        <aside
          v-if="selectedEntry && (isWideDesktop || inspectorOpen)"
          class="pr-inspector"
          :class="{
            'is-drawer': !isWideDesktop && !isMobile,
            'is-sheet': isMobile,
          }"
          :aria-label="'盘点详情：' + selectedEntry.name"
        >
          <div v-if="isMobile" class="pr-sheet-handle" aria-hidden="true" />

          <div class="pr-insp-head">
            <div class="pr-insp-title-wrap">
              <div class="pr-insp-kicker">原地快速盘点</div>
              <h2>{{ selectedEntry.name }}</h2>
              <div class="pr-insp-cat">{{ selectedEntry.category || "常备食品" }}</div>
            </div>
            <button
              v-if="!isWideDesktop"
              type="button"
              class="icon-btn"
              aria-label="关闭盘点面板"
              @click="inspectorOpen = false"
            >
              <Icon name="close" :size="20" />
            </button>
          </div>

          <!-- Photo Strip or Photo-less Prompt -->
          <div v-if="selectedEntry.photoIds.length" class="pr-insp-photos">
            <button
              v-for="(pid, idx) in selectedEntry.photoIds"
              :key="pid"
              type="button"
              class="pr-insp-photo-btn"
              :class="{ single: selectedEntry.photoIds.length === 1 }"
              :aria-label="'放大查看第 ' + (idx + 1) + ' 张照片'"
              @click="openLightbox(selectedEntry, idx)"
            >
              <img
                :src="media(pid, selectedEntry.photoIds.length > 1)"
                :alt="selectedEntry.name"
              />
              <span class="pr-insp-zoom">点击放大</span>
            </button>
          </div>
          <RouterLink
            v-else
            :to="'/edit/' + selectedEntry.id"
            class="pr-insp-no-photo"
          >
            <span>暂无包装照片</span>
            <span>去编辑页拍照 →</span>
          </RouterLink>

          <!-- Freshness Ribbon -->
          <div
            class="pr-insp-freshness"
            :class="
              pantryFreshnessInfo(
                selectedEntry.expiryDate,
                selectedEntry.quantity,
              ).tone
            "
          >
            <div class="pr-insp-fresh-title">
              {{
                pantryFreshnessInfo(
                  selectedEntry.expiryDate,
                  selectedEntry.quantity,
                ).label
              }}
            </div>
            <div class="pr-insp-fresh-dates rb-num">
              购买日：{{ selectedEntry.purchaseDate || "未记" }} · 到期日：{{
                selectedEntry.expiryDate || "未记"
              }}
            </div>
          </div>

          <!-- Stock Stepper Box -->
          <div class="pr-insp-stock-box">
            <div class="pr-insp-label">库存数量</div>
            <div class="pr-insp-stock-ctrl">
              <button
                type="button"
                class="btn secondary pr-insp-act-btn"
                :disabled="
                  pendingIds.has(selectedEntry.id) || selectedEntry.quantity === 0
                "
                @click="consumeOne(selectedEntry)"
              >
                − 吃掉一{{ selectedEntry.unit || "份" }}
              </button>
              <div class="pr-insp-qty rb-num">
                <strong class="rb-serif">{{ selectedEntry.quantity }}</strong>
                <span>{{ selectedEntry.unit || "份" }}</span>
              </div>
              <button
                type="button"
                class="btn primary pr-insp-act-btn"
                :disabled="pendingIds.has(selectedEntry.id)"
                @click="restocking = selectedEntry"
              >
                + 补货
              </button>
            </div>
          </div>

          <!-- One-tap Category -->
          <div class="pr-insp-section">
            <OptionPills
              option-key="pantryCategories"
              label="一键更改食品分类"
              tone="sage"
              compact
              :model-value="selectedEntry.category"
              :disabled="pendingIds.has(selectedEntry.id)"
              placeholder="输入新分类"
              @update:model-value="changeCategory(selectedEntry, $event)"
            />
          </div>

          <!-- One-tap Relocate -->
          <div class="pr-insp-section">
            <OptionPills
              option-key="pantryLocations"
              label="一键更改存放位置"
              tone="sage"
              compact
              allow-empty
              :max-length="100"
              :model-value="selectedEntry.location"
              :disabled="pendingIds.has(selectedEntry.id)"
              placeholder="输入新位置"
              @update:model-value="moveLocation(selectedEntry, $event)"
            />
          </div>

          <!-- One-tap Expiry Reset from Today -->
          <div class="pr-insp-section">
            <div class="pr-insp-label">从今天重设到期日</div>
            <div class="pr-insp-chips">
              <button
                v-for="preset in SHELF_LIFE_PRESETS"
                :key="preset.days"
                type="button"
                class="pr-insp-chip warm"
                :disabled="pendingIds.has(selectedEntry.id)"
                @click="applyExpiryPreset(selectedEntry, preset.days)"
              >
                {{ preset.label }}
              </button>
            </div>
          </div>

          <!-- Notes -->
          <div v-if="selectedEntry.notes" class="pr-insp-notes">
            {{ selectedEntry.notes }}
          </div>

          <!-- Footer Actions -->
          <div class="pr-insp-foot">
            <RouterLink :to="'/edit/' + selectedEntry.id" class="btn secondary">
              <Icon name="edit" :size="15" />完整编辑页
            </RouterLink>
            <button
              type="button"
              class="btn pr-insp-del-btn"
              :disabled="pendingIds.has(selectedEntry.id)"
              @click="
                operationError = '';
                deleting = selectedEntry;
              "
            >
              <Icon name="trash" :size="15" />移入回收站
            </button>
          </div>
        </aside>
      </div>
    </div>

    <!-- Quick Restock Modal / Sheet -->
    <PantryRestockModal
      v-if="restocking"
      :entry="restocking"
      :busy="pendingIds.has(restocking.id)"
      @close="restocking = null"
      @submit="submitRestock"
    />

    <!-- Delete Confirmation Modal / Sheet -->
    <Modal
      v-if="deleting"
      title="移走这份食品记录？"
      compact
      sheet
      @close="deleting = null"
    >
      <p v-if="operationError" class="notice error" role="alert">
        {{ operationError }}
      </p>
      <p>「{{ deleting.name }}」会移入回收站，30 天内可以随时恢复。</p>
      <div class="modal-actions">
        <button type="button" class="btn secondary" @click="deleting = null">
          取消
        </button>
        <button
          type="button"
          class="btn danger-btn"
          :disabled="pendingIds.has(deleting.id)"
          @click="confirmDelete(deleting)"
        >
          移入回收站
        </button>
      </div>
    </Modal>

    <!-- Multi-Photo Lightbox -->
    <PhotoLightbox
      v-if="lightboxOpen"
      :items="lightboxItems"
      :initial-index="lightboxIndex"
      @close="lightboxOpen = false"
    />
  </div>
</template>
