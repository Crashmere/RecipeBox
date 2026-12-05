<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useRoute, useRouter } from "vue-router";
import { api, base, notify, write } from "../api";
import { indexCardStyle } from "../categoryStyle";
import { moreSheetOpen } from "../shell";
import type { Entry } from "../types";
import Icon from "../components/Icon.vue";

type TrashKind = "all" | "recipe" | "pantry";

const VALID_KINDS: TrashKind[] = ["all", "recipe", "pantry"];

const route = useRoute();
const router = useRouter();

const entries = ref<Entry[]>([]);
const recipeCount = ref(0);
const pantryCount = ref(0);
const loading = ref(true);
const error = ref("");
const pendingIds = ref<Set<string>>(new Set());

const kindFilter = ref<TrashKind>(
  VALID_KINDS.includes(route.query.kind as TrashKind)
    ? (route.query.kind as TrashKind)
    : "all",
);
const q = ref(typeof route.query.q === "string" ? route.query.q : "");
const desktopSearchInput = ref<HTMLInputElement>();
const mobileSearchInput = ref<HTMLInputElement>();

let fetchAbort: AbortController | null = null;
let swallowNextSlash = false;
let swallowTimer: ReturnType<typeof setTimeout> | undefined;

async function load() {
  fetchAbort?.abort();
  fetchAbort = new AbortController();
  error.value = "";
  loading.value = true;
  try {
    const [trashList, activeList] = await Promise.all([
      api<Entry[]>("records?trash=1", { signal: fetchAbort.signal }),
      api<Entry[]>("records", { signal: fetchAbort.signal }).catch(
        () => [] as Entry[],
      ),
    ]);
    entries.value = trashList;
    recipeCount.value = activeList.filter((x) => x.kind === "recipe").length;
    pantryCount.value = activeList.filter((x) => x.kind === "pantry").length;
  } catch (e) {
    if (fetchAbort.signal.aborted) return;
    error.value = (e as Error).message;
  } finally {
    loading.value = false;
  }
}

// URL query sync
watch(
  [kindFilter, q],
  () => {
    const nextQuery: Record<string, string> = {};
    if (kindFilter.value !== "all") nextQuery.kind = kindFilter.value;
    if (q.value.trim()) nextQuery.q = q.value.trim();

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

function onSearchBeforeInput(e: Event) {
  const ie = e as InputEvent;
  if (swallowNextSlash && ie.data === "/") {
    swallowNextSlash = false;
    clearTimeout(swallowTimer);
    ie.preventDefault();
  }
}

function onGlobalKeydown(e: KeyboardEvent) {
  if (e.isComposing || e.keyCode === 229 || e.defaultPrevented) return;
  if (e.key === "Escape") {
    if (moreSheetOpen.value || document.querySelector("dialog[open]")) return;
    e.preventDefault();
    router.push("/");
    return;
  }
  if (
    e.key === "/" &&
    !e.metaKey &&
    !e.ctrlKey &&
    !e.altKey &&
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

onMounted(() => {
  load();
  window.addEventListener("keydown", onGlobalKeydown, true);
});

onBeforeUnmount(() => {
  fetchAbort?.abort();
  clearTimeout(swallowTimer);
  window.removeEventListener("keydown", onGlobalKeydown, true);
});

const trashRecipes = computed(() =>
  entries.value.filter((x) => x.kind === "recipe"),
);
const trashPantry = computed(() =>
  entries.value.filter((x) => x.kind === "pantry"),
);

const filtered = computed(() => {
  const query = q.value.trim().toLowerCase();
  return entries.value.filter((e) => {
    if (kindFilter.value !== "all" && e.kind !== kindFilter.value) return false;
    if (!query) return true;
    return [e.name, e.category, e.location, e.notes]
      .join(" ")
      .toLowerCase()
      .includes(query);
  });
});

function retentionInfo(e: Entry): {
  daysLeft: number;
  pct: number;
  urgent: boolean;
  expired: boolean;
  deletedDateText: string;
} {
  const deletedMs = e.deletedAt ? Date.parse(e.deletedAt) : NaN;
  const localDate = Number.isNaN(deletedMs)
    ? e.deletedAt?.slice(0, 10) || "未知时间"
    : new Date(deletedMs).toLocaleDateString("zh-CN", {
        year: "numeric",
        month: "2-digit",
        day: "2-digit",
      });

  if (Number.isNaN(deletedMs)) {
    return {
      daysLeft: 30,
      pct: 100,
      urgent: false,
      expired: false,
      deletedDateText: localDate,
    };
  }

  const deadline = deletedMs + 30 * 86400000;
  const diff = deadline - Date.now();
  const daysLeft = Math.max(0, Math.ceil(diff / 86400000));
  const pct = daysLeft <= 0 ? 0 : Math.max(8, Math.round((daysLeft / 30) * 100));
  return {
    daysLeft,
    pct,
    urgent: daysLeft > 0 && daysLeft <= 5,
    expired: diff <= 0,
    deletedDateText: localDate,
  };
}

function entryMetaText(e: Entry): string {
  if (e.kind === "recipe") {
    const parts: string[] = [];
    if (e.minutes) parts.push(`${e.minutes} 分钟`);
    if (e.logs.length) parts.push(`${e.logs.length} 次下厨`);
    if (!parts.length) parts.push("家庭菜谱");
    return parts.join(" · ");
  }
  const parts: string[] = [];
  if (e.location) parts.push(e.location);
  parts.push(`剩 ${e.quantity} ${e.unit || "份"}`);
  return parts.join(" · ");
}

async function restore(e: Entry) {
  if (pendingIds.value.has(e.id)) return;
  const next = new Set(pendingIds.value);
  next.add(e.id);
  pendingIds.value = next;

  try {
    await write(e.id, { revision: e.revision, action: "restore" });
    entries.value = entries.value.filter((x) => x.id !== e.id);
    if (e.kind === "recipe") recipeCount.value += 1;
    else pantryCount.value += 1;

    const target = e.kind === "recipe" ? "/recipes/" + e.id : "/pantry";
    notify(`已恢复「${e.name}」`, {
      label: "去查看 →",
      onClick: () => router.push(target),
    });
  } catch (err) {
    notify((err as Error).message);
  } finally {
    const cleared = new Set(pendingIds.value);
    cleared.delete(e.id);
    pendingIds.value = cleared;
  }
}
</script>

<template>
  <div class="workbench tr-workbench">
    <!-- Desktop Left Directory Sidebar -->
    <aside class="wb-sidebar" aria-label="工作台导航">
      <div class="wb-sidebar-top">
        <RouterLink to="/" class="wb-brand">
          <img :src="base + 'recipebox.svg'" alt="" />
          <div>
            <div class="wb-brand-name">RecipeBox</div>
            <div class="wb-brand-meta rb-num">
              <template v-if="!loading">
                {{ recipeCount }} 道菜 · {{ pantryCount }} 种常备
              </template>
              <template v-else>正在载入…</template>
            </div>
          </div>
        </RouterLink>

        <nav class="wb-space-switch" aria-label="主导航">
          <RouterLink to="/" class="wb-space-link">
            <Icon name="book" :size="15" />菜谱
          </RouterLink>
          <RouterLink to="/pantry" class="wb-space-link">
            <Icon name="box" :size="15" />常备
          </RouterLink>
        </nav>

        <div v-if="entries.length">
          <div class="wb-section-label">回收站筛选</div>
          <div class="wb-nav-list">
            <button
              type="button"
              class="wb-nav-item"
              :class="{ active: kindFilter === 'all' }"
              :aria-pressed="kindFilter === 'all'"
              @click="kindFilter = 'all'"
            >
              <span class="wb-nav-item-label">
                <Icon name="trash" :size="15" />全部待恢复
              </span>
              <span class="wb-nav-count rb-num">{{ entries.length }}</span>
            </button>
            <button
              type="button"
              class="wb-nav-item"
              :class="{ 'active-red': kindFilter === 'recipe' }"
              :aria-pressed="kindFilter === 'recipe'"
              @click="kindFilter = 'recipe'"
            >
              <span class="wb-nav-item-label">
                <Icon name="book" :size="15" />菜谱记录
              </span>
              <span class="wb-nav-count rb-num">{{ trashRecipes.length }}</span>
            </button>
            <button
              type="button"
              class="wb-nav-item"
              :class="{ 'active-sage': kindFilter === 'pantry' }"
              :aria-pressed="kindFilter === 'pantry'"
              @click="kindFilter = 'pantry'"
            >
              <span class="wb-nav-item-label">
                <Icon name="box" :size="15" />常备食品
              </span>
              <span class="wb-nav-count rb-num">{{ trashPantry.length }}</span>
            </button>
          </div>
        </div>
      </div>

      <div class="wb-sidebar-footer">
        <RouterLink to="/trash" class="wb-utility-link tr-sidebar-active">
          <span class="wb-nav-item-label">
            <Icon name="trash" :size="15" />回收站
          </span>
          <span class="pr-trash-badge rb-num">{{ entries.length }}</span>
        </RouterLink>
        <a :href="base + 'api/export'" class="wb-utility-link">
          <Icon name="download" :size="15" />导出备份 ZIP
        </a>
      </div>
    </aside>

    <!-- Main Workbench Canvas -->
    <div class="wb-main">
      <!-- Mobile Compact Header -->
      <header class="wb-mobile-header">
        <div class="wb-mobile-top">
          <RouterLink to="/" class="wb-mobile-brand">
            <img :src="base + 'recipebox.svg'" alt="" />
            <span>RecipeBox</span>
          </RouterLink>
          <div class="wb-mobile-top-actions">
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

        <div v-if="entries.length" class="wb-mobile-search-row">
          <label class="wb-search">
            <Icon name="search" :size="16" />
            <input
              ref="mobileSearchInput"
              v-model="q"
              placeholder="搜回收站里的菜谱或食品…"
              aria-label="搜索回收站"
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
            :disabled="!entries.length"
            placeholder="搜回收站里的菜谱或常备食品…"
            aria-label="搜索回收站"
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

        <RouterLink to="/" class="btn secondary">
          <Icon name="arrow" :size="15" />返回菜谱
        </RouterLink>
      </header>

      <!-- Trash Content -->
      <div class="tr-content">
        <div class="tr-header">
          <div>
            <div class="eyebrow">30 天保留期</div>
            <h1>回收站</h1>
            <p>
              不小心删掉的菜谱和常备食品会在此保留 30 天，随时可以一键恢复原样（含照片与下厨记录）。
            </p>
          </div>
        </div>

        <!-- Kind Filter Pills -->
        <div
          v-if="entries.length"
          class="tr-tabs"
          role="tablist"
          aria-label="回收站类型"
        >
          <button
            type="button"
            class="tr-tab"
            :class="{ active: kindFilter === 'all' }"
            @click="kindFilter = 'all'"
          >
            全部 <span class="rb-num">({{ entries.length }})</span>
          </button>
          <button
            type="button"
            class="tr-tab"
            :class="{ active: kindFilter === 'recipe' }"
            @click="kindFilter = 'recipe'"
          >
            菜谱 <span class="rb-num">({{ trashRecipes.length }})</span>
          </button>
          <button
            type="button"
            class="tr-tab"
            :class="{ active: kindFilter === 'pantry' }"
            @click="kindFilter = 'pantry'"
          >
            常备食品 <span class="rb-num">({{ trashPantry.length }})</span>
          </button>
        </div>

        <!-- Loading Skeletons -->
        <div v-if="loading" class="tr-list" aria-label="正在加载回收站">
          <div v-for="n in 3" :key="n" class="tr-skel-card">
            <div class="wb-skel-block tr-skel-badge" />
            <div class="tr-skel-body">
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

        <!-- Empty State -->
        <div v-else-if="!entries.length" class="empty tr-empty">
          <div class="empty-icon"><Icon name="trash" :size="34" /></div>
          <h3>回收站干干净净</h3>
          <p>
            这里没有待恢复的记录。删除菜谱或常备食品后，它们会先在这里暂存 30 天。
          </p>
          <div class="tr-empty-actions">
            <RouterLink to="/" class="btn secondary">浏览我的菜谱</RouterLink>
            <RouterLink to="/pantry" class="btn secondary">查看常备食品</RouterLink>
          </div>
        </div>

        <!-- Filtered Empty State -->
        <div v-else-if="!filtered.length" class="empty">
          <div class="empty-icon"><Icon name="search" :size="30" /></div>
          <h3>没有匹配的已删除记录</h3>
          <p>试试清除搜索词，或切换到「全部」分类。</p>
          <button
            type="button"
            class="btn secondary"
            @click="
              q = '';
              kindFilter = 'all';
            "
          >
            显示全部记录
          </button>
        </div>

        <!-- Trash List -->
        <div v-else class="tr-list">
          <article
            v-for="e in filtered"
            :key="e.id"
            class="tr-card"
            :class="{
              urgent: retentionInfo(e).urgent || retentionInfo(e).expired,
            }"
          >
            <div class="tr-card-left">
              <div
                class="tr-kind-badge"
                :style="{
                  '--idx-bg': indexCardStyle(e.category).bg,
                  '--idx-accent': indexCardStyle(e.category).accent,
                }"
                aria-hidden="true"
              >
                <Icon :name="e.kind === 'recipe' ? 'book' : 'box'" :size="20" />
              </div>

              <div class="tr-card-info">
                <div class="tr-card-pills">
                  <span class="tr-kind-pill">
                    {{ e.kind === "recipe" ? "菜谱" : "常备食品" }} ·
                    {{ e.category || "未分类" }}
                  </span>
                  <span
                    class="tr-countdown-pill rb-num"
                    :class="{
                      urgent:
                        retentionInfo(e).urgent || retentionInfo(e).expired,
                    }"
                  >
                    {{
                      retentionInfo(e).expired
                        ? "已过 30 天保留期"
                        : `还剩 ${retentionInfo(e).daysLeft} 天清理`
                    }}
                  </span>
                </div>

                <h3>{{ e.name }}</h3>

                <div class="tr-card-meta">
                  <span>{{ entryMetaText(e) }}</span>
                  <span>·</span>
                  <span class="rb-num">
                    {{ retentionInfo(e).deletedDateText }} 移入
                  </span>
                </div>

                <div class="tr-ret-track" aria-hidden="true">
                  <div
                    class="tr-ret-fill"
                    :class="{
                      urgent:
                        retentionInfo(e).urgent || retentionInfo(e).expired,
                    }"
                    :style="{ width: retentionInfo(e).pct + '%' }"
                  />
                </div>
              </div>
            </div>

            <button
              type="button"
              class="btn secondary tr-restore-btn"
              :disabled="pendingIds.has(e.id) || retentionInfo(e).expired"
              @click="restore(e)"
            >
              <Icon name="restore" :size="16" />
              {{
                retentionInfo(e).expired
                  ? "已过期"
                  : e.kind === "recipe"
                    ? "恢复菜谱"
                    : "恢复食品"
              }}
            </button>
          </article>
        </div>
      </div>
    </div>
  </div>
</template>
