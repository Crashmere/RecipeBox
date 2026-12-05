<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useRoute, useRouter } from "vue-router";
import { api, media, notify, write } from "../api";
import { indexCardStyle } from "../categoryStyle";
import {
  clearCookSession,
  loadCookSession,
  parseStepDuration,
  saveCookSession,
} from "../cookingUtils";
import { moreSheetOpen } from "../shell";
import { type CookLog, type Entry, today } from "../types";
import Icon from "../components/Icon.vue";
import Modal from "../components/Modal.vue";
import CookingTheater from "../components/CookingTheater.vue";
import CookLogModal from "../components/CookLogModal.vue";
import PhotoLightbox, {
  type LightboxItem,
} from "../components/PhotoLightbox.vue";

const route = useRoute();
const router = useRouter();

const entry = ref<Entry | null>(null);
const loading = ref(true);
const error = ref("");
const busy = ref(false);
const operationError = ref("");

// Optimistic favorite state
const favPending = ref(false);
const heartPop = ref(false);
let heartPopTimer: ReturnType<typeof setTimeout> | undefined;

// Gallery & Lightbox
const activePhoto = ref(0);
const lightbox = ref<{ items: LightboxItem[]; index: number } | null>(null);

// Prep & Stovetop focus state (persisted per-recipe in sessionStorage)
const checked = ref<number[]>([]);
const completedSteps = ref<number[]>([]);
const activeStep = ref(0);
const sessionLoaded = ref(false);

// Cooking Theater & Modals
const theaterOpen = ref(false);
const theaterInitialStep = ref(0);
const logOpen = ref(false);
const editingLog = ref<CookLog & { photoIds: string[] }>({
  id: "",
  date: today(),
  note: "",
  rating: 0,
  photoIds: [],
});
const confirmDelete = ref(false);
const removeLog = ref<CookLog | null>(null);

// Floating/Sticky Top Bar state
const moreOpen = ref(false);
const moreWrap = ref<HTMLElement>();
const heroRef = ref<HTMLElement>();
const scrolledPastHero = ref(false);

let fetchAbort: AbortController | null = null;
let heroObserver: IntersectionObserver | null = null;

const logs = computed(() =>
  [...(entry.value?.logs || [])].sort((a, b) => b.date.localeCompare(a.date)),
);

const avgRating = computed(() => {
  const rated = logs.value.filter((l) => l.rating > 0);
  if (!rated.length) return null;
  const sum = rated.reduce((acc, l) => acc + l.rating, 0);
  return (sum / rated.length).toFixed(1);
});

const stepDurations = computed(() =>
  (entry.value?.steps || []).map((text) => parseStepDuration(text)),
);

const heroCategoryStyle = computed(() =>
  indexCardStyle(entry.value?.category || ""),
);

const coverLightboxItems = computed<LightboxItem[]>(() => {
  const e = entry.value;
  if (!e) return [];
  return e.photoIds.map((id, i) => ({
    url: media(id),
    thumbUrl: media(id, true),
    caption:
      i === 0
        ? `${e.name} · 封面成品`
        : `${e.name} · 照片 ${i + 1}`,
  }));
});

function syncTitle() {
  if (entry.value?.name) {
    document.title = `${entry.value.name} · RecipeBox`;
  }
}

watch(
  () => entry.value?.name,
  () => {
    syncTitle();
  },
);

watch(
  [checked, completedSteps, activeStep],
  () => {
    if (!sessionLoaded.value || !entry.value) return;
    saveCookSession(entry.value.id, {
      date: today(),
      checkedIngredients: checked.value,
      completedSteps: completedSteps.value,
      activeStep: activeStep.value,
    });
  },
  { deep: true },
);

async function load() {
  fetchAbort?.abort();
  fetchAbort = new AbortController();
  loading.value = true;
  error.value = "";
  sessionLoaded.value = false;
  try {
    const data = await api<Entry>("records/" + route.params.id, {
      signal: fetchAbort.signal,
    });
    if (data.kind === "pantry") {
      router.replace("/edit/" + data.id);
      return;
    }
    entry.value = data;
    activePhoto.value = 0;
    const saved = loadCookSession(data.id);
    checked.value = saved.checkedIngredients.filter(
      (i) => i < data.ingredients.length,
    );
    completedSteps.value = saved.completedSteps.filter(
      (i) => i < data.steps.length,
    );
    activeStep.value =
      saved.activeStep < data.steps.length ? saved.activeStep : 0;
    sessionLoaded.value = true;
    syncTitle();
  } catch (e) {
    if (fetchAbort.signal.aborted) return;
    error.value = (e as Error).message;
  } finally {
    loading.value = false;
  }
}

function goBack() {
  const back = window.history.state?.back;
  if (
    typeof back === "string" &&
    back.startsWith("/") &&
    !back.startsWith("/edit/") &&
    !back.startsWith("/new")
  ) {
    router.back();
  } else {
    router.push("/");
  }
}

async function mutate(action: string, extra: object = {}) {
  if (!entry.value || busy.value) return false;
  busy.value = true;
  operationError.value = "";
  try {
    entry.value = await write(entry.value.id, {
      revision: entry.value.revision,
      action,
      ...extra,
    });
    return true;
  } catch (e) {
    operationError.value = (e as Error).message;
    notify(operationError.value);
    return false;
  } finally {
    busy.value = false;
  }
}

async function toggleFavorite() {
  if (!entry.value || favPending.value) return;
  const current = entry.value;
  const previousFav = current.favorite;
  const nextFav = !previousFav;

  favPending.value = true;
  entry.value = { ...current, favorite: nextFav };
  heartPop.value = true;
  clearTimeout(heartPopTimer);
  heartPopTimer = setTimeout(() => {
    heartPop.value = false;
  }, 300);

  try {
    const saved = await write(current.id, {
      revision: current.revision,
      action: "favorite",
      favorite: nextFav,
    });
    entry.value = saved;
    notify(saved.favorite ? "已加入拿手好菜" : "已取消收藏");
  } catch (err) {
    if (entry.value) {
      entry.value = { ...entry.value, favorite: previousFav };
    }
    notify((err as Error).message);
  } finally {
    favPending.value = false;
  }
}

function toggleIngredient(idx: number) {
  if (!entry.value) return;
  if (checked.value.includes(idx)) {
    checked.value = checked.value.filter((x) => x !== idx);
  } else {
    checked.value = [...checked.value, idx];
    if (checked.value.length === entry.value.ingredients.length) {
      notify("全部食材已备齐，可以开火啦！");
    }
  }
}

function resetPrep() {
  checked.value = [];
  notify("已重置备菜清单");
}

function toggleStepComplete(idx: number) {
  if (!entry.value) return;
  if (completedSteps.value.includes(idx)) {
    completedSteps.value = completedSteps.value.filter((x) => x !== idx);
  } else {
    completedSteps.value = [...completedSteps.value, idx];
    if (idx + 1 < entry.value.steps.length) {
      activeStep.value = idx + 1;
    }
  }
}

function resetStepProgress() {
  completedSteps.value = [];
  activeStep.value = 0;
  if (entry.value) {
    saveCookSession(entry.value.id, {
      date: today(),
      checkedIngredients: checked.value,
      completedSteps: [],
      activeStep: 0,
    });
  }
  notify("已重置做法进度");
}

function openTheater(startIdx = 0) {
  if (!entry.value?.steps.length) return;
  theaterInitialStep.value = startIdx;
  theaterOpen.value = true;
}

function openLogModal(l?: CookLog) {
  editingLog.value = l
    ? { ...l, photoIds: [...(l.photoIds || [])] }
    : { id: "", date: today(), note: "", rating: 0, photoIds: [] };
  operationError.value = "";
  logOpen.value = true;
}

async function handleSaveLog(payload: CookLog & { photoIds: string[] }) {
  if (await mutate("log", { log: payload })) {
    logOpen.value = false;
    notify(payload.id ? "下厨记录已更新" : "下厨的这一刻，记下了");
  }
}

function openDeleteConfirm() {
  moreOpen.value = false;
  operationError.value = "";
  confirmDelete.value = true;
}

function openRemoveLogConfirm(l: CookLog) {
  operationError.value = "";
  removeLog.value = l;
}

async function trash() {
  if (await mutate("delete")) {
    if (entry.value) clearCookSession(entry.value.id);
    notify("已移入回收站，30 天内可恢复");
    router.push("/");
  }
}

function openLogLightbox(l: CookLog, index: number) {
  const e = entry.value;
  if (!e || !l.photoIds?.length) return;
  lightbox.value = {
    items: l.photoIds.map((id, i) => ({
      url: media(id),
      thumbUrl: media(id, true),
      caption: `${e.name} · ${l.date} 下厨照片 ${i + 1}`,
    })),
    index,
  };
}

function onDocumentClick(e: MouseEvent) {
  if (!moreOpen.value) return;
  const node = e.target as Node;
  if (!moreWrap.value?.contains(node)) {
    moreOpen.value = false;
  }
}

function onWindowKeydown(e: KeyboardEvent) {
  if (e.isComposing || e.keyCode === 229 || e.defaultPrevented) return;
  if (e.key === "Escape") {
    if (moreOpen.value) {
      moreOpen.value = false;
      return;
    }
    if (
      theaterOpen.value ||
      logOpen.value ||
      confirmDelete.value ||
      removeLog.value ||
      lightbox.value ||
      moreSheetOpen.value ||
      document.querySelector("dialog[open]")
    ) {
      return;
    }
    e.preventDefault();
    goBack();
    return;
  }
  if (
    (e.key === "e" || e.key === "E") &&
    !e.metaKey &&
    !e.ctrlKey &&
    !e.altKey &&
    entry.value?.id
  ) {
    const target = e.target as HTMLElement | null;
    if (
      target &&
      (target.tagName === "INPUT" ||
        target.tagName === "TEXTAREA" ||
        target.tagName === "SELECT" ||
        target.isContentEditable)
    ) {
      return;
    }
    if (
      theaterOpen.value ||
      logOpen.value ||
      confirmDelete.value ||
      removeLog.value ||
      lightbox.value ||
      moreSheetOpen.value ||
      document.querySelector("dialog[open]")
    ) {
      return;
    }
    e.preventDefault();
    router.push("/edit/" + entry.value.id);
  }
}

function setupHeroObserver() {
  heroObserver?.disconnect();
  if (!heroRef.value || typeof IntersectionObserver === "undefined") return;
  heroObserver = new IntersectionObserver(
    (entries) => {
      const first = entries[0];
      scrolledPastHero.value = !first.isIntersecting;
    },
    { threshold: 0.05 },
  );
  heroObserver.observe(heroRef.value);
}

watch(heroRef, () => {
  setupHeroObserver();
});

onMounted(() => {
  load();
  document.addEventListener("click", onDocumentClick);
  window.addEventListener("keydown", onWindowKeydown);
});

onBeforeUnmount(() => {
  fetchAbort?.abort();
  heroObserver?.disconnect();
  clearTimeout(heartPopTimer);
  document.removeEventListener("click", onDocumentClick);
  window.removeEventListener("keydown", onWindowKeydown);
});
</script>

<template>
  <div class="dt-page">
    <!-- Loading Skeleton -->
    <div v-if="loading" class="dt-shell dt-loading" aria-label="正在翻开菜谱">
      <div class="dt-skel-hero" />
      <div class="dt-deck">
        <div class="dt-skel-card">
          <div class="dt-skel-line short" />
          <div class="dt-skel-line title" />
          <div class="dt-skel-line" />
        </div>
      </div>
    </div>

    <!-- Error State -->
    <div v-else-if="error" class="dt-shell dt-status-wrap">
      <div class="dt-sticky-bar">
        <button type="button" class="dt-pill-btn" @click="goBack">
          <Icon name="arrow" :size="17" />
          <span>返回</span>
        </button>
      </div>
      <div class="notice error" role="alert">
        {{ error }}
        <button type="button" class="btn secondary" @click="load">
          重新加载
        </button>
      </div>
    </div>

    <!-- Deleted / Trash State -->
    <div v-else-if="entry && entry.deletedAt" class="dt-shell dt-status-wrap">
      <div class="dt-sticky-bar">
        <button type="button" class="dt-pill-btn" @click="goBack">
          <Icon name="arrow" :size="17" />
          <span>返回</span>
        </button>
      </div>
      <div class="empty">
        <div class="empty-icon">
          <Icon name="trash" :size="34" />
        </div>
        <h2>这道菜在回收站里</h2>
        <p>恢复后即可继续查看食材、做法与下厨日记。</p>
        <button
          type="button"
          class="btn primary"
          :disabled="busy"
          @click="mutate('restore')"
        >
          恢复菜谱
        </button>
      </div>
    </div>

    <!-- Active Recipe Detail (Concept C: Stovetop Focus Deck) -->
    <template v-else-if="entry">
      <!-- Sticky / Floating Glass Top Bar -->
      <header
        class="dt-topbar"
        :class="{ 'is-stuck': scrolledPastHero }"
        aria-label="菜谱操作栏"
      >
        <div class="dt-topbar-inner">
          <button
            type="button"
            class="dt-glass-btn"
            aria-label="返回菜谱列表"
            @click="goBack"
          >
            <Icon name="arrow" :size="17" />
            <span>返回</span>
          </button>

          <span v-if="scrolledPastHero" class="dt-topbar-title rb-serif">
            {{ entry.name }}
          </span>

          <div class="dt-topbar-actions">
            <button
              type="button"
              class="dt-glass-icon-btn"
              :class="{ liked: entry.favorite, pop: heartPop }"
              :disabled="favPending"
              :aria-label="entry.favorite ? '取消收藏' : '收藏菜谱'"
              :aria-pressed="entry.favorite"
              @click="toggleFavorite"
            >
              <Icon name="heart" :size="19" />
            </button>

            <RouterLink
              :to="'/edit/' + entry.id"
              class="dt-glass-icon-btn"
              aria-label="编辑菜谱"
            >
              <Icon name="edit" :size="18" />
            </RouterLink>

            <div ref="moreWrap" class="dt-more-wrap">
              <button
                type="button"
                class="dt-glass-icon-btn"
                aria-label="更多操作"
                :aria-expanded="moreOpen"
                @click.stop="moreOpen = !moreOpen"
              >
                <Icon name="more" :size="19" />
              </button>

              <div v-if="moreOpen" class="dt-more-menu" role="menu">
                <RouterLink
                  :to="'/edit/' + entry.id"
                  role="menuitem"
                  @click="moreOpen = false"
                >
                  <Icon name="edit" :size="16" />
                  <span>编辑菜谱</span>
                </RouterLink>
                <button
                  type="button"
                  role="menuitem"
                  class="danger"
                  @click="openDeleteConfirm"
                >
                  <Icon name="trash" :size="16" />
                  <span>移入回收站</span>
                </button>
              </div>
            </div>
          </div>
        </div>
      </header>

      <!-- Hero Gallery (Photo) OR Index-Card Hero (Photo-less) -->
      <section
        ref="heroRef"
        class="dt-hero"
        :class="{ 'is-index': !entry.photoIds.length }"
      >
        <template v-if="entry.photoIds.length">
          <button
            type="button"
            class="dt-hero-media"
            aria-label="查看大图"
            @click="
              lightbox = { items: coverLightboxItems, index: activePhoto }
            "
          >
            <img
              :src="media(entry.photoIds[activePhoto])"
              :alt="entry.name"
            />
            <span class="dt-hero-scrim" aria-hidden="true" />
          </button>

          <div v-if="entry.photoIds.length > 1" class="dt-hero-dots">
            <button
              v-for="(id, i) in entry.photoIds"
              :key="id"
              type="button"
              class="dt-hero-dot"
              :class="{ active: activePhoto === i }"
              :aria-label="'切换第 ' + (i + 1) + ' 张封面'"
              @click="activePhoto = i"
            />
          </div>

          <span class="dt-hero-count rb-num">
            {{ activePhoto + 1 }} / {{ entry.photoIds.length }}
          </span>
        </template>

        <div
          v-else
          class="dt-hero-index"
          :style="{
            '--idx-bg': heroCategoryStyle.bg,
            '--idx-accent': heroCategoryStyle.accent,
          }"
        >
          <div class="dt-hero-index-inner">
            <div class="dt-hero-index-bar" />
            <span class="dt-hero-index-kicker">
              {{ heroCategoryStyle.kicker }} · {{ entry.category || "家常菜" }}
            </span>
          </div>
          <div class="dt-hero-index-watermark" aria-hidden="true">
            <Icon name="book" :size="112" />
          </div>
        </div>
      </section>

      <!-- Overlapping Warm Paper Deck -->
      <div class="dt-deck">
        <!-- Header Summary Card -->
        <section class="dt-card dt-header-card">
          <div class="dt-header-top">
            <div class="dt-header-title-wrap">
              <div class="dt-badges">
                <span class="dt-cat-pill">{{ entry.category || "菜谱" }}</span>
                <span
                  v-for="tag in entry.tags"
                  :key="tag"
                  class="dt-tag-pill"
                >
                  # {{ tag }}
                </span>
              </div>
              <h1 class="rb-serif">{{ entry.name }}</h1>
            </div>

            <div class="dt-primary-ctas">
              <button
                v-if="entry.steps.length"
                type="button"
                class="btn primary dt-theater-cta"
                @click="openTheater(activeStep)"
              >
                <Icon name="expand" :size="17" />
                <span>全屏灶台剧场</span>
              </button>
              <RouterLink
                v-else
                :to="'/edit/' + entry.id"
                class="btn primary dt-theater-cta"
              >
                <Icon name="edit" :size="17" />
                <span>补充做法步骤</span>
              </RouterLink>

              <button
                type="button"
                class="btn secondary dt-log-cta"
                @click="openLogModal()"
              >
                <Icon name="plus" :size="17" />
                <span>记一次</span>
              </button>
            </div>
          </div>

          <!-- 3-Stat Strip -->
          <div class="dt-stat-strip">
            <div class="dt-stat-box">
              <span class="dt-stat-label">参考耗时</span>
              <strong class="dt-stat-val rb-num">
                {{ entry.minutes ? entry.minutes + " 分钟" : "随手做" }}
              </strong>
            </div>
            <div class="dt-stat-box">
              <span class="dt-stat-label">参考份量</span>
              <strong class="dt-stat-val rb-num">
                {{ entry.servings ? entry.servings + " 人份" : "家常份" }}
              </strong>
            </div>
            <div class="dt-stat-box">
              <span class="dt-stat-label">下厨记录</span>
              <strong class="dt-stat-val rb-num">
                做过 {{ entry.logs.length }} 次
                <template v-if="avgRating"> · ★ {{ avgRating }}</template>
              </strong>
            </div>
          </div>

          <!-- Story / Tips Callout -->
          <div v-if="entry.notes" class="dt-story-box">
            <span class="dt-story-label">这道菜的故事与小窍门</span>
            <p>{{ entry.notes }}</p>
          </div>
        </section>

        <!-- Tactile Ingredient Prep Tiles -->
        <section class="dt-section" aria-labelledby="prep-heading">
          <div class="dt-section-head">
            <div class="dt-section-title-group">
              <h2 id="prep-heading" class="rb-serif">备菜磁贴</h2>
              <span
                v-if="entry.ingredients.length"
                class="dt-progress-pill rb-num"
                :class="{
                  done: checked.length === entry.ingredients.length,
                }"
              >
                已备 {{ checked.length }} / {{ entry.ingredients.length }}
              </span>
            </div>
            <button
              v-if="checked.length"
              type="button"
              class="text-btn dt-reset-btn"
              @click="resetPrep"
            >
              全部重置
            </button>
          </div>

          <div v-if="entry.ingredients.length" class="dt-prep-grid">
            <button
              v-for="(item, i) in entry.ingredients"
              :key="i"
              type="button"
              class="dt-prep-tile"
              :class="{ done: checked.includes(i) }"
              :aria-pressed="checked.includes(i)"
              @click="toggleIngredient(i)"
            >
              <div class="dt-prep-tile-top">
                <span class="dt-prep-name">{{ item.name }}</span>
                <span class="dt-prep-check">
                  <Icon v-if="checked.includes(i)" name="check" :size="13" />
                </span>
              </div>
              <span class="dt-prep-amount rb-num">
                {{ item.amount || "适量" }}
              </span>
            </button>
          </div>

          <div v-else class="dt-empty-card">
            <p>还没记食材，下次做的时候补上吧。</p>
            <RouterLink :to="'/edit/' + entry.id" class="text-btn">
              去编辑补充食材 →
            </RouterLink>
          </div>
        </section>

        <!-- Interactive In-Place Focus Step Deck -->
        <section class="dt-section" aria-labelledby="steps-heading">
          <div class="dt-section-head">
            <div class="dt-section-title-group">
              <h2 id="steps-heading" class="rb-serif">灶台步骤卡</h2>
              <span v-if="entry.steps.length" class="dt-section-hint">
                点一步即放大聚焦
              </span>
            </div>
            <div class="dt-section-actions">
              <button
                v-if="completedSteps.length"
                type="button"
                class="text-btn dt-reset-btn"
                @click="resetStepProgress"
              >
                重置步骤
              </button>
              <button
                v-if="entry.steps.length"
                type="button"
                class="text-btn"
                @click="openTheater(activeStep)"
              >
                全屏剧场 →
              </button>
            </div>
          </div>

          <div v-if="entry.steps.length" class="dt-steps-list">
            <article
              v-for="(text, i) in entry.steps"
              :key="i"
              class="dt-step-card"
              :class="{
                active: activeStep === i,
                done: completedSteps.includes(i),
              }"
              @click="activeStep = i"
            >
              <div class="dt-step-head">
                <div class="dt-step-badges">
                  <span class="dt-step-num rb-num">
                    {{
                      completedSteps.includes(i)
                        ? "✓ 已完成"
                        : "第 " + (i + 1) + " 步"
                    }}
                  </span>
                  <button
                    v-if="stepDurations[i]"
                    type="button"
                    class="dt-step-timer-chip rb-num"
                    @click.stop="openTheater(i)"
                  >
                    <Icon name="clock" :size="13" />
                    <span>{{ stepDurations[i]?.label }}</span>
                  </button>
                </div>

                <button
                  type="button"
                  class="dt-step-done-btn"
                  :class="{ done: completedSteps.includes(i) }"
                  @click.stop="toggleStepComplete(i)"
                >
                  {{ completedSteps.includes(i) ? "撤销完成" : "标为完成" }}
                </button>
              </div>

              <p class="dt-step-text">{{ text }}</p>
            </article>
          </div>

          <div v-else class="dt-empty-card">
            <p>还没记做法步骤，凭记忆慢慢补齐。</p>
            <RouterLink :to="'/edit/' + entry.id" class="text-btn">
              去编辑补充做法 →
            </RouterLink>
          </div>
        </section>

        <!-- Cook Logs Timeline -->
        <section class="dt-card dt-logs-card" aria-labelledby="logs-heading">
          <div class="dt-section-head">
            <h2 id="logs-heading" class="rb-serif">下厨档案</h2>
            <button
              type="button"
              class="btn secondary dt-add-log-btn"
              @click="openLogModal()"
            >
              <Icon name="plus" :size="16" />
              <span>记一次下厨</span>
            </button>
          </div>

          <div v-if="logs.length" class="dt-log-summary">
            <span class="rb-num">共做过 {{ logs.length }} 次</span>
            <template v-if="avgRating">
              <span class="dt-dot" aria-hidden="true">·</span>
              <span class="dt-avg-star rb-num">★ {{ avgRating }} 平均分</span>
            </template>
            <span class="dt-dot" aria-hidden="true">·</span>
            <span class="rb-num">最近 {{ logs[0].date }}</span>
          </div>

          <div v-if="!logs.length" class="dt-logs-empty">
            <p>味道如何，下次火候或调味怎么调整？<br />把每一次尝试都留在这里。</p>
            <button
              type="button"
              class="btn primary"
              @click="openLogModal()"
            >
              <Icon name="plus" :size="16" />
              <span>记下第一次下厨</span>
            </button>
          </div>

          <div v-else class="dt-timeline">
            <article v-for="l in logs" :key="l.id" class="dt-timeline-item">
              <span class="dt-timeline-node" aria-hidden="true" />
              <div class="dt-timeline-card">
                <div class="dt-timeline-head">
                  <div class="dt-timeline-date-wrap">
                    <strong class="rb-num">{{ l.date }}</strong>
                    <span
                      v-if="l.rating"
                      class="dt-timeline-stars"
                      :aria-label="l.rating + ' 星'"
                    >
                      {{ "★".repeat(l.rating) }}{{ "☆".repeat(5 - l.rating) }}
                    </span>
                  </div>
                  <div class="dt-timeline-actions">
                    <button
                      type="button"
                      class="text-btn dt-log-act-btn"
                      @click="openLogModal(l)"
                    >
                      修改
                    </button>
                    <button
                      type="button"
                      class="text-btn muted dt-log-act-btn"
                      @click="openRemoveLogConfirm(l)"
                    >
                      删除
                    </button>
                  </div>
                </div>

                <p v-if="l.note" class="dt-timeline-note">{{ l.note }}</p>

                <div v-if="l.photoIds?.length" class="dt-timeline-photos">
                  <button
                    v-for="(id, pi) in l.photoIds"
                    :key="id"
                    type="button"
                    class="dt-log-thumb"
                    :aria-label="'查看 ' + l.date + ' 下厨照片 ' + (pi + 1)"
                    @click="openLogLightbox(l, pi)"
                  >
                    <img
                      :src="media(id, true)"
                      :alt="
                        entry.name + ' · ' + l.date + ' 下厨照片 ' + (pi + 1)
                      "
                      loading="lazy"
                    />
                  </button>
                </div>
              </div>
            </article>
          </div>
        </section>

        <!-- Footer -->
        <footer class="dt-footer">
          <span class="rb-num"
            >最近更新于 {{ entry.updatedAt.slice(0, 10) }}</span
          >
          <button
            type="button"
            class="text-btn danger"
            @click="openDeleteConfirm"
          >
            <Icon name="trash" :size="16" />
            <span>移入回收站</span>
          </button>
        </footer>
      </div>
    </template>

    <!-- Multi-photo Lightbox -->
    <PhotoLightbox
      v-if="lightbox"
      :items="lightbox.items"
      :initial-index="lightbox.index"
      @close="lightbox = null"
    />

    <!-- Fullscreen Cooking Theater -->
    <CookingTheater
      v-if="theaterOpen && entry"
      :recipe-name="entry.name"
      :steps="entry.steps"
      :ingredients="entry.ingredients"
      :checked-ingredients="checked"
      :initial-step="theaterInitialStep"
      @close="theaterOpen = false"
      @toggle-ingredient="toggleIngredient"
      @step-change="activeStep = $event"
      @finish="
        theaterOpen = false;
        openLogModal();
      "
    />

    <!-- Cook Log Sheet / Modal -->
    <CookLogModal
      v-if="logOpen && entry"
      :recipe-name="entry.name"
      :initial-log="editingLog"
      :busy="busy"
      :error="operationError"
      @close="logOpen = false"
      @save="handleSaveLog"
    />

    <!-- Delete Recipe Confirmation -->
    <Modal
      v-if="confirmDelete"
      title="把这道菜收起来？"
      compact
      sheet
      @close="confirmDelete = false"
    >
      <p v-if="operationError" class="notice error" role="alert">
        {{ operationError }}
      </p>
      <p>
        「{{ entry?.name }}」会移入回收站，照片和下厨日记也会保留。30
        天内可以恢复。
      </p>
      <div class="modal-actions">
        <button
          type="button"
          class="btn secondary"
          @click="confirmDelete = false"
        >
          保留菜谱
        </button>
        <button
          type="button"
          class="btn danger-btn"
          :disabled="busy"
          @click="trash"
        >
          移入回收站
        </button>
      </div>
    </Modal>

    <!-- Delete Cook Log Confirmation -->
    <Modal
      v-if="removeLog"
      title="删除这次下厨记录？"
      compact
      sheet
      @close="removeLog = null"
    >
      <p v-if="operationError" class="notice error" role="alert">
        {{ operationError }}
      </p>
      <p>
        仅删除
        {{ removeLog.date }} 的这次下厨记录及照片，不影响菜谱和其他下厨记录。
      </p>
      <div class="modal-actions">
        <button type="button" class="btn secondary" @click="removeLog = null">
          取消
        </button>
        <button
          type="button"
          class="btn danger-btn"
          :disabled="busy"
          @click="
            async () => {
              if (await mutate('remove_log', { log: removeLog }))
                removeLog = null;
            }
          "
        >
          删除记录
        </button>
      </div>
    </Modal>
  </div>
</template>
