<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { onBeforeRouteLeave, useRoute, useRouter } from "vue-router";
import {
  ApiError,
  api,
  base,
  forget,
  notify,
  persist,
  stored,
  write,
} from "../api";
import ConflictDiffModal from "../components/ConflictDiffModal.vue";
import Icon from "../components/Icon.vue";
import Modal from "../components/Modal.vue";
import Photos from "../components/Photos.vue";
import { parseStepDuration } from "../cookingUtils";
import {
  PANTRY_LOCATION_PRESETS,
  PANTRY_UNITS,
  RECIPE_MINUTE_PRESETS,
  RECIPE_SERVING_PRESETS,
  RECIPE_TAG_PRESETS,
  SHELF_LIFE_PRESETS,
  addDaysISO,
  canonicalEntry,
  extractFrequentLocations,
  extractFrequentTags,
  pantryFreshnessInfo,
  parseBulkIngredients,
  parseBulkSteps,
} from "../editorUtils";
import {
  type Entry,
  blank,
  pantryCategories,
  recipeCategories,
  today,
} from "../types";

interface IngRow {
  uid: string;
  name: string;
  amount: string;
}

interface StepRow {
  uid: string;
  text: string;
}

let rowSeq = 0;
const nextUid = (prefix: string) => `${prefix}_${++rowSeq}_${Date.now()}`;

const route = useRoute();
const router = useRouter();
const id = String(route.params.id || "");
const initialKind: Entry["kind"] = route.path.startsWith("/pantry")
  ? "pantry"
  : "recipe";

const entry = ref<Entry>(blank(initialKind));
const ingRows = ref<IngRow[]>([]);
const stepRows = ref<StepRow[]>([]);
const serverBaseline = ref<Entry | null>(null);
const snapshot = ref("");

const loading = ref(true);
const saving = ref(false);
const photosBusy = ref(false);
const ready = ref(false);
const saved = ref(false);
const error = ref("");
const restored = ref(false);
const conflict = ref(false);
const storageKey = "draft:" + (id || initialKind);

const pending = ref(
  stored<{ body: string; key: string }>(
    "pending:records" + (id ? "/" + id : ""),
  ),
);
const staleDraft = ref<Entry | null>(null);
const serverLatest = ref<Entry | null>(null);
const diffOpen = ref(false);
const diffLoading = ref(false);
const diffError = ref("");

const leaveTo = ref("");
const allowLeave = ref(false);

const tagInput = ref("");
const customCategory = ref(false);
const customUnit = ref(false);
const suggestedTags = ref<string[]>(RECIPE_TAG_PRESETS);
const suggestedLocations = ref<string[]>(PANTRY_LOCATION_PRESETS);

const bulkIngOpen = ref(false);
const bulkIngText = ref("");
const bulkStepOpen = ref(false);
const bulkStepText = ref("");

const ingNameInputs = ref<HTMLInputElement[]>([]);
const stepTextareas = ref<HTMLTextAreaElement[]>([]);

let suggestAbort: AbortController | null = null;

const isPantry = computed(() => entry.value.kind === "pantry");
const categories = computed(() =>
  isPantry.value ? pantryCategories : recipeCategories,
);

const backTo = computed(() =>
  isPantry.value ? "/pantry" : id ? "/recipes/" + id : "/",
);
const backLabel = computed(() =>
  isPantry.value ? "常备食品" : id ? "返回详情" : "我的菜谱",
);
const fallbackRecordUrl = computed(() => {
  if (!id) return "";
  return isPantry.value ? `${base}pantry` : `${base}recipes/${id}`;
});

function buildPayload(): Entry {
  const cleanIngs = isPantry.value
    ? []
    : ingRows.value.map((r) => ({
        name: r.name.trim(),
        amount: r.amount.trim(),
      }));
  const cleanSteps = isPantry.value
    ? []
    : stepRows.value.map((r) => r.text);
  return {
    ...entry.value,
    ingredients: cleanIngs,
    steps: cleanSteps,
    minutes: Number(entry.value.minutes || 0),
    servings: Number(entry.value.servings || 0),
    quantity: Number(entry.value.quantity || 0),
  };
}

function hydrateFromEntry(src: Entry) {
  entry.value = JSON.parse(JSON.stringify(src));
  if (src.kind === "pantry") {
    ingRows.value = [];
    stepRows.value = [];
    customCategory.value =
      Boolean(src.category) && !pantryCategories.includes(src.category);
    customUnit.value = Boolean(src.unit) && !PANTRY_UNITS.includes(src.unit);
  } else {
    const ings = (src.ingredients || []).map((i) => ({
      uid: nextUid("ing"),
      name: i.name || "",
      amount: i.amount || "",
    }));
    if (!ings.length) ings.push({ uid: nextUid("ing"), name: "", amount: "" });
    ingRows.value = ings;

    const steps = (src.steps || []).map((s) => ({
      uid: nextUid("stp"),
      text: s || "",
    }));
    if (!steps.length) steps.push({ uid: nextUid("stp"), text: "" });
    stepRows.value = steps;

    customCategory.value =
      Boolean(src.category) && !recipeCategories.includes(src.category);
  }
}

const dirty = computed(() => {
  if (!ready.value) return false;
  return JSON.stringify(canonicalEntry(buildPayload())) !== snapshot.value;
});

const filledIngCount = computed(
  () => ingRows.value.filter((r) => r.name.trim() || r.amount.trim()).length,
);
const filledStepCount = computed(
  () => stepRows.value.filter((r) => r.text.trim()).length,
);

const parsedBulkIngredients = computed(() =>
  parseBulkIngredients(bulkIngText.value),
);
const parsedBulkSteps = computed(() => parseBulkSteps(bulkStepText.value));

const freshness = computed(() =>
  pantryFreshnessInfo(entry.value.expiryDate, entry.value.quantity),
);

const modeBadge = computed(() => {
  if (isPantry.value) return id ? "编辑储物标签" : "添加常备食品";
  return id ? "编辑菜谱" : "记一道新菜";
});

const statusText = computed(() => {
  if (photosBusy.value) return "正在处理照片，完成后即可保存";
  if (saving.value) return "正在保存…";
  if (pending.value) return "上次保存待确认，请核对";
  if (dirty.value || restored.value) return "有未保存修改 · 已暂存本机";
  return "内容已是最新";
});

function syncTitle() {
  const title = entry.value.name.trim();
  if (title) {
    document.title = `${title} · RecipeBox`;
  } else {
    document.title = `${modeBadge.value} · RecipeBox`;
  }
}

watch(
  () => [entry.value.name, isPantry.value],
  () => syncTitle(),
  { immediate: true },
);

async function loadSuggestions() {
  suggestAbort?.abort();
  suggestAbort = new AbortController();
  try {
    const records = await api<Entry[]>("records", {
      signal: suggestAbort.signal,
    });
    suggestedTags.value = extractFrequentTags(records, 10);
    suggestedLocations.value = extractFrequentLocations(records, 8);
  } catch {
    // Non-critical enrichment; fall back silently to curated presets
  }
}

onMounted(async () => {
  try {
    if (pending.value) {
      try {
        const result = await api<Entry>("operations/" + pending.value.key);
        saved.value = true;
        forget(storageKey);
        forget("pending:records" + (id ? "/" + id : ""));
        notify("上次保存已成功，已找回记录");
        await router.replace(
          result.kind === "pantry" ? "/pantry" : "/recipes/" + result.id,
        );
        return;
      } catch (e) {
        if (!(e instanceof ApiError && e.status === 404)) throw e;
      }
    }

    let loaded = blank(initialKind);
    if (id) {
      loaded = await api<Entry>("records/" + id);
    }
    if (loaded.deletedAt) {
      error.value = "这条记录在回收站中，请先恢复。";
      return;
    }

    serverBaseline.value = JSON.parse(JSON.stringify(loaded));
    snapshot.value = JSON.stringify(canonicalEntry(loaded));

    const draft = stored<{ entry: Entry; at: number }>(storageKey);
    if (draft && Date.now() - draft.at < 86400000) {
      const draftCanonical = JSON.stringify(canonicalEntry(draft.entry));
      if (draftCanonical === snapshot.value) {
        forget(storageKey);
        hydrateFromEntry(loaded);
      } else if (draft.entry.revision === loaded.revision) {
        hydrateFromEntry(draft.entry);
        restored.value = true;
      } else {
        hydrateFromEntry(loaded);
        staleDraft.value = draft.entry;
        serverLatest.value = loaded;
        error.value =
          "本机保留了一份较早版本的草稿。你可以核对版本差异后决定是否恢复。";
      }
    } else {
      if (draft) forget(storageKey);
      hydrateFromEntry(loaded);
    }

    ready.value = true;
    loadSuggestions();
  } catch (e) {
    error.value = (e as Error).message;
  } finally {
    loading.value = false;
  }
});

watch(
  [entry, ingRows, stepRows],
  () => {
    if (!ready.value || saved.value) return;
    if (dirty.value) {
      persist(storageKey, { entry: buildPayload(), at: Date.now() });
    } else {
      forget(storageKey);
      restored.value = false;
    }
  },
  { deep: true },
);

function beforeUnload(e: BeforeUnloadEvent) {
  if ((dirty.value || photosBusy.value) && !saved.value) {
    e.preventDefault();
    e.returnValue = "";
  }
}

window.addEventListener("beforeunload", beforeUnload);
onBeforeUnmount(() => {
  window.removeEventListener("beforeunload", beforeUnload);
  suggestAbort?.abort();
});

onBeforeRouteLeave((to) => {
  if (!saved.value && !allowLeave.value && (dirty.value || photosBusy.value)) {
    leaveTo.value = to.fullPath;
    return false;
  }
  return true;
});

function discardDraft() {
  if (!serverBaseline.value) return;
  hydrateFromEntry(serverBaseline.value);
  forget(storageKey);
  restored.value = false;
  staleDraft.value = null;
  conflict.value = false;
  error.value = "";
  notify("已放弃本机草稿，恢复至最新内容");
}

function addTag(raw?: string) {
  const source = typeof raw === "string" ? raw : tagInput.value;
  const parts = source
    .split(/[,，、\n]/)
    .map((x) => x.trim())
    .filter(Boolean);
  if (!parts.length) return;
  entry.value.tags = [...new Set([...entry.value.tags, ...parts])].slice(0, 20);
  if (typeof raw !== "string") tagInput.value = "";
}

function removeTag(tag: string) {
  entry.value.tags = entry.value.tags.filter((t) => t !== tag);
}

function toggleQuickTag(tag: string) {
  if (entry.value.tags.includes(tag)) {
    removeTag(tag);
  } else {
    addTag(tag);
  }
}

function moveRow<T>(items: T[], index: number, offset: number) {
  const target = index + offset;
  if (target < 0 || target >= items.length) return;
  const [v] = items.splice(index, 1);
  items.splice(target, 0, v);
}

async function addIngredientRow(afterIndex?: number) {
  if (ingRows.value.length >= 100) return;
  const idx =
    typeof afterIndex === "number" ? afterIndex + 1 : ingRows.value.length;
  ingRows.value.splice(idx, 0, { uid: nextUid("ing"), name: "", amount: "" });
  await nextTick();
  ingNameInputs.value[idx]?.focus();
}

function removeIngredientRow(index: number) {
  ingRows.value.splice(index, 1);
  if (!ingRows.value.length) {
    ingRows.value.push({ uid: nextUid("ing"), name: "", amount: "" });
  }
}

async function addStepRow(afterIndex?: number) {
  if (stepRows.value.length >= 100) return;
  const idx =
    typeof afterIndex === "number" ? afterIndex + 1 : stepRows.value.length;
  stepRows.value.splice(idx, 0, { uid: nextUid("stp"), text: "" });
  await nextTick();
  stepTextareas.value[idx]?.focus();
}

function removeStepRow(index: number) {
  stepRows.value.splice(index, 1);
  if (!stepRows.value.length) {
    stepRows.value.push({ uid: nextUid("stp"), text: "" });
  }
}

function applyBulkIngredients() {
  const items = parsedBulkIngredients.value;
  if (!items.length) return;
  const nonEmpty = ingRows.value.filter(
    (r) => r.name.trim() || r.amount.trim(),
  );
  const appended = items.map((x) => ({
    uid: nextUid("ing"),
    name: x.name,
    amount: x.amount,
  }));
  ingRows.value = [...nonEmpty, ...appended].slice(0, 100);
  bulkIngOpen.value = false;
  bulkIngText.value = "";
  notify(`已导入 ${appended.length} 项食材`);
}

function applyBulkSteps() {
  const items = parsedBulkSteps.value;
  if (!items.length) return;
  const nonEmpty = stepRows.value.filter((r) => r.text.trim());
  const appended = items.map((text) => ({
    uid: nextUid("stp"),
    text,
  }));
  stepRows.value = [...nonEmpty, ...appended].slice(0, 100);
  bulkStepOpen.value = false;
  bulkStepText.value = "";
  notify(`已导入 ${appended.length} 个烹饪步骤`);
}

function adjustQuantity(delta: number) {
  const next = Math.max(0, Math.min(9999, Number(entry.value.quantity || 0) + delta));
  entry.value.quantity = next;
}

function applyShelfLife(days: number) {
  const baseDate = entry.value.purchaseDate || today();
  entry.value.expiryDate = addDaysISO(baseDate, days);
  notify(`已推算到期日：${entry.value.expiryDate}`);
}

async function openConflictDiff() {
  diffOpen.value = true;
  if (!id) return;
  diffLoading.value = true;
  diffError.value = "";
  try {
    serverLatest.value = await api<Entry>("records/" + id);
  } catch (e) {
    diffError.value = (e as Error).message;
  } finally {
    diffLoading.value = false;
  }
}

function useServerVersion() {
  if (!serverLatest.value) return;
  serverBaseline.value = JSON.parse(JSON.stringify(serverLatest.value));
  snapshot.value = JSON.stringify(canonicalEntry(serverLatest.value));
  hydrateFromEntry(serverLatest.value);
  forget(storageKey);
  staleDraft.value = null;
  restored.value = false;
  conflict.value = false;
  error.value = "";
  diffOpen.value = false;
  notify("已采用服务器最新版本");
}

function keepLocalAndAlign() {
  if (!serverLatest.value) return;
  if (staleDraft.value) {
    hydrateFromEntry(staleDraft.value);
    staleDraft.value = null;
  }
  entry.value.revision = serverLatest.value.revision;
  entry.value.logs = serverLatest.value.logs;
  serverBaseline.value = JSON.parse(JSON.stringify(serverLatest.value));
  snapshot.value = JSON.stringify(canonicalEntry(serverLatest.value));
  conflict.value = false;
  error.value = "";
  diffOpen.value = false;
  notify(`已对齐最新版本 v${serverLatest.value.revision}，请确认后再次保存`);
}

async function save() {
  if (saving.value || photosBusy.value) return;
  if (!isPantry.value) addTag();
  saving.value = true;
  error.value = "";
  conflict.value = false;
  try {
    const data = pending.value
      ? JSON.parse(pending.value.body)
      : buildPayload();
    for (const field of ["minutes", "servings", "quantity"]) {
      data[field] = Number(data[field] || 0);
    }
    const result = await write(id, data);
    saved.value = true;
    forget(storageKey);
    notify(isPantry.value ? "常备食品已保存" : "菜谱已保存");
    router.push(isPantry.value ? "/pantry" : "/recipes/" + result.id);
  } catch (e) {
    error.value = (e as Error).message;
    conflict.value = e instanceof ApiError && e.status === 409;
    pending.value = stored("pending:records" + (id ? "/" + id : ""));
    if (conflict.value && id) {
      await openConflictDiff();
    }
  } finally {
    saving.value = false;
  }
}
</script>

<template>
  <div class="ed-page">
    <!-- Focused Sticky Glass Top Bar -->
    <header class="ed-topbar">
      <div class="ed-topbar-inner">
        <RouterLink :to="backTo" class="ed-back-pill">
          <Icon name="arrow" :size="17" />
          <span>{{ backLabel }}</span>
        </RouterLink>

        <div class="ed-topbar-center">
          <span class="ed-mode-pill" :class="{ 'is-pantry': isPantry }">
            {{ modeBadge }}
          </span>
          <span v-if="entry.name.trim()" class="ed-topbar-title rb-serif">
            {{ entry.name.trim() }}
          </span>
        </div>

        <div class="ed-topbar-end">
          <button
            v-if="(dirty || restored) && !pending && serverBaseline"
            type="button"
            class="ed-discard-btn"
            @click="discardDraft"
          >
            放弃草稿
          </button>
        </div>
      </div>
    </header>

    <div v-if="loading" class="ed-shell">
      <div class="ed-skeleton-card">
        <div class="ed-skel-line short" />
        <div class="ed-skel-line title" />
        <div class="ed-skel-line" />
      </div>
    </div>

    <form v-else-if="ready" class="ed-form" @submit.prevent="save">
      <!-- Contextual Status Banners -->
      <div
        v-if="restored || pending || staleDraft || error"
        class="ed-banners"
      >
        <div v-if="restored" class="notice ed-banner">
          <span>已恢复上次未保存的草稿。</span>
          <button
            v-if="serverBaseline"
            type="button"
            class="btn secondary"
            @click="discardDraft"
          >
            放弃草稿
          </button>
        </div>

        <div v-if="pending" class="notice ed-banner is-warn">
          <span>
            上次保存结果尚未确认。请点击底部「核对上次保存」，期间草稿会保持原样。
          </span>
        </div>

        <div v-if="staleDraft" class="notice ed-banner is-warn">
          <span>本机保留了一份较早版本的未提交草稿。</span>
          <button type="button" class="btn secondary" @click="openConflictDiff">
            核对版本差异
          </button>
        </div>

        <div v-if="error" class="notice error ed-banner" role="alert">
          <span>{{ error }}</span>
          <button
            v-if="conflict"
            type="button"
            class="btn secondary"
            @click="openConflictDiff"
          >
            核对版本差异
          </button>
        </div>
      </div>

      <!-- Mode B: Pantry Storage Tag Card -->
      <div v-if="isPantry" class="ed-pantry-shell" :inert="!!pending">
        <section class="ed-pantry-tag-card">
          <div class="ed-freshness-ribbon" :class="`is-${freshness.tone}`">
            <span class="ed-freshness-text">
              <Icon name="clock" :size="15" />
              <span>{{ freshness.label }}</span>
            </span>
            <span class="ed-freshness-stock rb-num">
              当前库存：{{ entry.quantity || 0 }} {{ entry.unit || "份" }}
            </span>
          </div>

          <div class="ed-pantry-head-body">
            <div class="ed-pantry-photo-col">
              <Photos
                v-model="entry.photoIds"
                kind="pantry"
                variant="card"
                :title="entry.name"
                @busy="photosBusy = $event"
              />
            </div>

            <div class="ed-pantry-meta-col">
              <label class="ed-label" for="pantry-name-input">
                食品名称 <span class="required">*</span>
              </label>
              <input
                id="pantry-name-input"
                v-model="entry.name"
                required
                maxlength="120"
                class="ed-title-input rb-serif"
                placeholder="例如：番茄鸡蛋挂面"
              />

              <div class="ed-subblock">
                <div class="ed-subblock-head">
                  <span class="ed-label">食品分类</span>
                  <button
                    type="button"
                    class="text-btn ed-inline-toggle"
                    @click="customCategory = !customCategory"
                  >
                    {{ customCategory ? "返回预设分类" : "自定义分类" }}
                  </button>
                </div>
                <input
                  v-if="customCategory"
                  v-model="entry.category"
                  maxlength="40"
                  placeholder="输入自定义食品分类"
                />
                <div v-else class="ed-pill-group">
                  <button
                    v-for="c in categories"
                    :key="c"
                    type="button"
                    class="ed-pill"
                    :class="{ 'is-active-sage': entry.category === c }"
                    :aria-pressed="entry.category === c"
                    @click="entry.category = c"
                  >
                    {{ c }}
                  </button>
                </div>
              </div>
            </div>
          </div>
        </section>

        <div class="ed-pantry-grid">
          <!-- Stock Stepper & Unit Card -->
          <section class="ed-card">
            <div class="ed-card-head">
              <div class="ed-card-title-wrap">
                <Icon name="box" :size="18" />
                <h2>库存数量</h2>
              </div>
              <span class="ed-card-hint">一键增减或直接输入</span>
            </div>

            <div class="ed-stock-dial">
              <button
                type="button"
                class="ed-dial-btn"
                aria-label="减少 1"
                :disabled="entry.quantity <= 0"
                @click="adjustQuantity(-1)"
              >
                <Icon name="minus" :size="20" />
              </button>
              <div class="ed-dial-center">
                <input
                  v-model.number="entry.quantity"
                  type="number"
                  inputmode="numeric"
                  aria-label="剩余数量"
                  required
                  min="0"
                  max="9999"
                  class="ed-dial-input rb-serif rb-num"
                />
                <span class="ed-dial-unit">{{ entry.unit || "份" }}</span>
              </div>
              <button
                type="button"
                class="ed-dial-btn is-plus"
                aria-label="增加 1"
                :disabled="entry.quantity >= 9999"
                @click="adjustQuantity(1)"
              >
                <Icon name="plus" :size="20" />
              </button>
            </div>

            <div class="ed-subblock">
              <div class="ed-subblock-head">
                <span class="ed-label">计量单位</span>
                <button
                  type="button"
                  class="text-btn ed-inline-toggle"
                  @click="customUnit = !customUnit"
                >
                  {{ customUnit ? "选常用单位" : "自定义单位" }}
                </button>
              </div>
              <input
                v-if="customUnit"
                v-model="entry.unit"
                maxlength="100"
                placeholder="例如：袋 / 盒 / 克"
              />
              <div v-else class="ed-pill-group">
                <button
                  v-for="u in PANTRY_UNITS"
                  :key="u"
                  type="button"
                  class="ed-pill"
                  :class="{ 'is-active-sage': entry.unit === u }"
                  :aria-pressed="entry.unit === u"
                  @click="entry.unit = u"
                >
                  {{ u }}
                </button>
              </div>
            </div>
          </section>

          <!-- Location & Notes Card -->
          <section class="ed-card">
            <div class="ed-card-head">
              <div class="ed-card-title-wrap">
                <Icon name="edit" :size="18" />
                <h2>存放位置与备注</h2>
              </div>
            </div>

            <div class="ed-subblock">
              <label class="ed-label" for="pantry-location-input">放在哪里</label>
              <input
                id="pantry-location-input"
                v-model="entry.location"
                maxlength="100"
                placeholder="例如：厨房上层橱柜"
              />
              <div class="ed-pill-group ed-mt-sm">
                <button
                  v-for="loc in suggestedLocations"
                  :key="loc"
                  type="button"
                  class="ed-pill"
                  :class="{ 'is-active-sage': entry.location === loc }"
                  @click="entry.location = entry.location === loc ? '' : loc"
                >
                  {{ loc }}
                </button>
              </div>
            </div>

            <div class="ed-subblock ed-mt-md">
              <label class="ed-label" for="pantry-notes-input">备注</label>
              <textarea
                id="pantry-notes-input"
                v-model="entry.notes"
                rows="3"
                maxlength="10000"
                placeholder="口味、开封提醒、回购参考…"
              />
            </div>
          </section>
        </div>

        <!-- Expiry Calculator Card -->
        <section class="ed-card">
          <div class="ed-card-head">
            <div class="ed-card-title-wrap">
              <Icon name="clock" :size="18" />
              <h2>购买与保质期推算</h2>
            </div>
            <span class="ed-card-hint">按包装保质期一键算出到期日</span>
          </div>

          <div class="ed-date-grid">
            <label class="field">
              购买日期
              <span class="date-input">
                <input v-model="entry.purchaseDate" type="date" class="rb-num" />
              </span>
            </label>
            <label class="field">
              到期日期
              <span class="date-input">
                <input
                  v-model="entry.expiryDate"
                  type="date"
                  class="rb-num"
                  :min="entry.purchaseDate || undefined"
                />
              </span>
            </label>
          </div>

          <div class="ed-shelf-row">
            <span class="ed-label">快捷推算：</span>
            <div class="ed-pill-group">
              <button
                v-for="preset in SHELF_LIFE_PRESETS"
                :key="preset.days"
                type="button"
                class="ed-pill"
                @click="applyShelfLife(preset.days)"
              >
                {{ preset.label }}
              </button>
              <button
                v-if="entry.expiryDate"
                type="button"
                class="ed-pill"
                @click="entry.expiryDate = ''"
              >
                清空到期日
              </button>
            </div>
          </div>
        </section>
      </div>

      <!-- Mode A: Recipe WYSIWYG Cookbook Sheet -->
      <div v-else class="ed-recipe-shell" :inert="!!pending">
        <!-- Hero Photo Theater + Filmstrip -->
        <Photos
          v-model="entry.photoIds"
          kind="recipe"
          variant="hero"
          :category="entry.category"
          :title="entry.name"
          @busy="photosBusy = $event"
        />

        <!-- Overlapping Editorial Title & Meta Card -->
        <section class="ed-header-card">
          <div class="ed-title-row">
            <div class="ed-title-input-wrap">
              <label class="ed-sr-only" for="recipe-name-input">菜名</label>
              <input
                id="recipe-name-input"
                v-model="entry.name"
                required
                maxlength="120"
                class="ed-title-input rb-serif"
                placeholder="写下菜名，例如：妈妈的番茄炒蛋 *"
              />
            </div>

            <button
              type="button"
              class="ed-fav-pill"
              :class="{ 'is-liked': entry.favorite }"
              :aria-pressed="entry.favorite"
              @click="entry.favorite = !entry.favorite"
            >
              <Icon name="heart" :size="17" />
              <span>{{ entry.favorite ? "拿手好菜" : "收藏拿手菜" }}</span>
            </button>
          </div>

          <!-- Category Quick-Pick Pills -->
          <div class="ed-subblock">
            <div class="ed-subblock-head">
              <span class="ed-label">菜谱分类</span>
              <button
                type="button"
                class="text-btn ed-inline-toggle"
                @click="customCategory = !customCategory"
              >
                {{ customCategory ? "返回预设分类" : "自定义分类" }}
              </button>
            </div>
            <input
              v-if="customCategory"
              v-model="entry.category"
              maxlength="40"
              placeholder="输入自定义菜谱分类"
            />
            <div v-else class="ed-pill-group">
              <button
                v-for="c in categories"
                :key="c"
                type="button"
                class="ed-pill"
                :class="{ 'is-active': entry.category === c }"
                :aria-pressed="entry.category === c"
                @click="entry.category = c"
              >
                {{ c }}
              </button>
            </div>
          </div>

          <!-- Time & Servings Quick Presets -->
          <div class="ed-meta-strip">
            <div class="ed-meta-box">
              <div class="ed-meta-box-head">
                <span class="ed-label">
                  <Icon name="clock" :size="14" />大约用时
                </span>
                <span class="ed-meta-val rb-num">
                  {{ entry.minutes ? entry.minutes + " 分钟" : "可不填" }}
                </span>
              </div>
              <div class="ed-meta-controls">
                <button
                  v-for="m in RECIPE_MINUTE_PRESETS"
                  :key="m"
                  type="button"
                  class="ed-pill rb-num"
                  :class="{ 'is-active': entry.minutes === m }"
                  @click="entry.minutes = entry.minutes === m ? 0 : m"
                >
                  {{ m }}分
                </button>
                <input
                  type="number"
                  inputmode="numeric"
                  aria-label="自定义用时（分钟）"
                  class="ed-mini-num rb-num"
                  :value="entry.minutes || ''"
                  min="0"
                  max="10080"
                  placeholder="自填"
                  @input="
                    entry.minutes = Number(
                      ($event.target as HTMLInputElement).value,
                    )
                  "
                />
              </div>
            </div>

            <div class="ed-meta-box">
              <div class="ed-meta-box-head">
                <span class="ed-label">
                  <Icon name="users" :size="14" />适合几人吃
                </span>
                <span class="ed-meta-val rb-num">
                  {{ entry.servings ? entry.servings + " 人份" : "可不填" }}
                </span>
              </div>
              <div class="ed-meta-controls">
                <button
                  v-for="s in RECIPE_SERVING_PRESETS"
                  :key="s"
                  type="button"
                  class="ed-pill rb-num"
                  :class="{ 'is-active': entry.servings === s }"
                  @click="entry.servings = entry.servings === s ? 0 : s"
                >
                  {{ s }}人
                </button>
                <input
                  type="number"
                  inputmode="numeric"
                  aria-label="自定义人数"
                  class="ed-mini-num rb-num"
                  :value="entry.servings || ''"
                  min="0"
                  max="100"
                  placeholder="自填"
                  @input="
                    entry.servings = Number(
                      ($event.target as HTMLInputElement).value,
                    )
                  "
                />
              </div>
            </div>
          </div>

          <!-- Tags with Family Quick Suggestions -->
          <div class="ed-subblock">
            <span class="ed-label">风味与场景标签</span>
            <div class="ed-pill-group ed-mt-xs">
              <button
                v-for="tag in entry.tags"
                :key="tag"
                type="button"
                class="ed-pill is-active"
                @click="removeTag(tag)"
              >
                <span>#{{ tag }}</span>
                <Icon name="close" :size="14" />
              </button>
              <button
                v-for="tag in suggestedTags.filter(
                  (t) => !entry.tags.includes(t),
                )"
                :key="tag"
                type="button"
                class="ed-pill is-dashed"
                @click="toggleQuickTag(tag)"
              >
                + {{ tag }}
              </button>
            </div>
            <div class="ed-tag-input-row">
              <input
                v-model="tagInput"
                maxlength="200"
                placeholder="输入新标签后回车添加，如：下饭、快手"
                @keydown.enter.prevent="addTag()"
              />
              <button
                type="button"
                class="btn secondary"
                @click="addTag()"
              >
                添加
              </button>
            </div>
          </div>
        </section>

        <!-- Two-Column Recipe Paper Body -->
        <div class="ed-paper-grid">
          <!-- Left Column: Ingredients -->
          <section class="ed-card">
            <div class="ed-card-head">
              <div class="ed-card-title-wrap">
                <span class="ed-sec-num rb-serif">01</span>
                <h2>准备食材</h2>
                <span class="ed-count-badge rb-num">{{ filledIngCount }} 项</span>
              </div>
              <button
                type="button"
                class="text-btn"
                @click="bulkIngOpen = true"
              >
                <Icon name="paste" :size="15" />批量粘贴
              </button>
            </div>

            <div class="ed-ing-list">
              <div
                v-for="(row, i) in ingRows"
                :key="row.uid"
                class="ed-ing-row"
              >
                <div class="ed-ing-inputs">
                  <input
                    :ref="
                      (el) => {
                        if (el) ingNameInputs[i] = el as HTMLInputElement;
                      }
                    "
                    v-model="row.name"
                    :aria-label="'食材 ' + (i + 1)"
                    placeholder="食材，如番茄"
                    maxlength="100"
                  />
                  <input
                    v-model="row.amount"
                    :aria-label="'用量 ' + (i + 1)"
                    placeholder="用量，如 2 个"
                    maxlength="100"
                    @keydown.enter.prevent="addIngredientRow(i)"
                  />
                </div>
                <div class="ed-ing-actions">
                  <button
                    type="button"
                    class="icon-btn ed-row-btn"
                    :aria-label="'上移食材 ' + (i + 1)"
                    :disabled="i === 0"
                    @click="moveRow(ingRows, i, -1)"
                  >
                    <Icon name="up" :size="16" />
                  </button>
                  <button
                    type="button"
                    class="icon-btn ed-row-btn"
                    :aria-label="'下移食材 ' + (i + 1)"
                    :disabled="i === ingRows.length - 1"
                    @click="moveRow(ingRows, i, 1)"
                  >
                    <Icon name="down" :size="16" />
                  </button>
                  <button
                    type="button"
                    class="icon-btn ed-row-btn"
                    :aria-label="'移除食材 ' + (i + 1)"
                    @click="removeIngredientRow(i)"
                  >
                    <Icon name="close" :size="16" />
                  </button>
                </div>
              </div>
            </div>

            <button
              type="button"
              class="ed-add-row"
              :disabled="ingRows.length >= 100"
              @click="addIngredientRow()"
            >
              <Icon name="plus" :size="17" />
              <span>添加一种食材</span>
              <small class="ed-add-hint">（用量框按回车快速续行）</small>
            </button>
          </section>

          <!-- Right Column: Steps & Story -->
          <div class="ed-paper-right">
            <section class="ed-card">
              <div class="ed-card-head">
                <div class="ed-card-title-wrap">
                  <span class="ed-sec-num rb-serif">02</span>
                  <h2>开始做菜</h2>
                  <span class="ed-count-badge rb-num"
                    >{{ filledStepCount }} 步</span
                  >
                </div>
                <button
                  type="button"
                  class="text-btn"
                  @click="bulkStepOpen = true"
                >
                  <Icon name="paste" :size="15" />批量粘贴
                </button>
              </div>

              <div class="ed-step-list">
                <div
                  v-for="(row, i) in stepRows"
                  :key="row.uid"
                  class="ed-step-card"
                >
                  <div class="ed-step-head">
                    <div class="ed-step-badge-wrap">
                      <span class="ed-step-num rb-num">
                        {{ String(i + 1).padStart(2, "0") }}
                      </span>
                      <span class="ed-step-label">第 {{ i + 1 }} 步</span>
                      <span
                        v-if="parseStepDuration(row.text)"
                        class="ed-step-timer rb-num"
                      >
                        <Icon name="clock" :size="13" />
                        {{ parseStepDuration(row.text)?.label }}
                      </span>
                    </div>

                    <div class="ed-step-actions">
                      <button
                        type="button"
                        class="icon-btn ed-row-btn"
                        :aria-label="'上移步骤 ' + (i + 1)"
                        :disabled="i === 0"
                        @click="moveRow(stepRows, i, -1)"
                      >
                        <Icon name="up" :size="16" />
                      </button>
                      <button
                        type="button"
                        class="icon-btn ed-row-btn"
                        :aria-label="'下移步骤 ' + (i + 1)"
                        :disabled="i === stepRows.length - 1"
                        @click="moveRow(stepRows, i, 1)"
                      >
                        <Icon name="down" :size="16" />
                      </button>
                      <button
                        type="button"
                        class="icon-btn ed-row-btn"
                        :aria-label="'在步骤 ' + (i + 1) + ' 后插入一步'"
                        :disabled="stepRows.length >= 100"
                        @click="addStepRow(i)"
                      >
                        <Icon name="plus" :size="16" />
                      </button>
                      <button
                        type="button"
                        class="icon-btn ed-row-btn"
                        :aria-label="'移除步骤 ' + (i + 1)"
                        @click="removeStepRow(i)"
                      >
                        <Icon name="close" :size="16" />
                      </button>
                    </div>
                  </div>

                  <textarea
                    :ref="
                      (el) => {
                        if (el) stepTextareas[i] = el as HTMLTextAreaElement;
                      }
                    "
                    v-model="row.text"
                    rows="3"
                    :aria-label="'步骤 ' + (i + 1)"
                    maxlength="4000"
                    placeholder="写下做法，带上“20分钟”等时间词将在做菜模式自动生成计时器…"
                  />
                </div>
              </div>

              <button
                type="button"
                class="ed-add-row"
                :disabled="stepRows.length >= 100"
                @click="addStepRow()"
              >
                <Icon name="plus" :size="17" />添加下一步做法
              </button>
            </section>

            <section class="ed-card">
              <div class="ed-card-head">
                <div class="ed-card-title-wrap">
                  <Icon name="edit" :size="18" />
                  <h2 id="story-heading">这道菜的小故事</h2>
                </div>
                <span class="ed-card-hint">选填</span>
              </div>
              <textarea
                v-model="entry.notes"
                rows="4"
                maxlength="10000"
                aria-labelledby="story-heading"
                placeholder="是谁的拿手菜？有什么火候或调味小诀窍？"
              />
              <p class="ed-story-motto">
                <Icon name="leaf" :size="15" />
                <span>
                  不用像大厨一样精确，适量、少许、凭感觉，也都是家的配方。
                </span>
              </p>
            </section>
          </div>
        </div>
      </div>

      <!-- Floating Glass Pill Save Dock -->
      <div class="ed-save-dock-wrap">
        <div class="ed-save-dock">
          <div class="ed-save-status">
            <span
              class="ed-status-dot"
              :class="{
                'is-busy': photosBusy || saving || !!pending,
                'is-dirty': (dirty || restored) && !photosBusy && !saving,
              }"
            />
            <span class="ed-status-text">{{ statusText }}</span>
          </div>

          <button
            class="btn primary ed-save-btn"
            type="submit"
            :disabled="saving || photosBusy"
          >
            <Icon name="check" :size="17" />
            <span>
              {{
                saving
                  ? "保存中…"
                  : pending
                    ? "核对上次保存"
                    : isPantry
                      ? "保存食品"
                      : "保存菜谱"
              }}
            </span>
          </button>
        </div>
      </div>
    </form>

    <div v-else-if="error" class="ed-shell">
      <div class="notice error">{{ error }}</div>
    </div>

    <!-- Modal 1: Smart Bulk Paste Ingredients -->
    <Modal
      v-if="bulkIngOpen"
      title="智能批量粘贴食材"
      subtitle="自动兼容空格、冒号、短横线与数字序号（如“1. 番茄：2个”）"
      sheet
      @close="bulkIngOpen = false"
    >
      <div class="ed-bulk-body">
        <textarea
          v-model="bulkIngText"
          rows="6"
          aria-label="批量食材文本"
          placeholder="1. 番茄：2个&#10;鸡蛋 3 个&#10;盐 - 适量"
        />
        <div class="ed-bulk-preview">
          <div class="ed-bulk-preview-head">
            <span>实时解析预览</span>
            <span class="rb-num">识别到 {{ parsedBulkIngredients.length }} 项</span>
          </div>
          <div v-if="parsedBulkIngredients.length" class="ed-bulk-chips">
            <span
              v-for="(item, idx) in parsedBulkIngredients"
              :key="idx"
              class="ed-bulk-chip"
            >
              <strong>{{ item.name }}</strong>
              <span v-if="item.amount" class="muted">{{ item.amount }}</span>
            </span>
          </div>
          <p v-else class="muted small">
            粘贴多行食材后，这里会实时展示拆分结果。
          </p>
        </div>
      </div>
      <div class="modal-actions">
        <button
          type="button"
          class="btn secondary"
          @click="bulkIngOpen = false"
        >
          取消
        </button>
        <button
          type="button"
          class="btn primary"
          :disabled="!parsedBulkIngredients.length"
          @click="applyBulkIngredients"
        >
          追加这 {{ parsedBulkIngredients.length }} 项到清单
        </button>
      </div>
    </Modal>

    <!-- Modal 2: Smart Bulk Paste Steps -->
    <Modal
      v-if="bulkStepOpen"
      title="智能批量粘贴步骤"
      subtitle="每行一步，自动清理“1.”、“第一步：”等前缀并识别计时"
      sheet
      @close="bulkStepOpen = false"
    >
      <div class="ed-bulk-body">
        <textarea
          v-model="bulkStepText"
          rows="6"
          aria-label="批量步骤文本"
          placeholder="1. 番茄划十字烫去外皮切块&#10;2. 热油爆香姜蒜，中火翻炒 3 分钟&#10;3. 加水转小火慢炖 20 分钟"
        />
        <div class="ed-bulk-preview">
          <div class="ed-bulk-preview-head">
            <span>实时解析预览</span>
            <span class="rb-num">识别到 {{ parsedBulkSteps.length }} 步</span>
          </div>
          <div v-if="parsedBulkSteps.length" class="ed-bulk-step-list">
            <div
              v-for="(st, idx) in parsedBulkSteps"
              :key="idx"
              class="ed-bulk-step-item"
            >
              <span class="ed-step-num rb-num">
                {{ String(idx + 1).padStart(2, "0") }}
              </span>
              <span class="ed-bulk-step-text">{{ st }}</span>
              <span v-if="parseStepDuration(st)" class="ed-step-timer rb-num">
                <Icon name="clock" :size="12" />
                {{ parseStepDuration(st)?.label }}
              </span>
            </div>
          </div>
          <p v-else class="muted small">
            粘贴多行做法后，这里会实时展示分步与计时预览。
          </p>
        </div>
      </div>
      <div class="modal-actions">
        <button
          type="button"
          class="btn secondary"
          @click="bulkStepOpen = false"
        >
          取消
        </button>
        <button
          type="button"
          class="btn primary"
          :disabled="!parsedBulkSteps.length"
          @click="applyBulkSteps"
        >
          追加这 {{ parsedBulkSteps.length }} 步到做法
        </button>
      </div>
    </Modal>

    <!-- Modal 3: 409 / Stale Draft Field-Level Conflict Diff -->
    <ConflictDiffModal
      v-if="diffOpen"
      :server="serverLatest"
      :local="staleDraft || buildPayload()"
      :loading="diffLoading"
      :load-error="diffError"
      :fallback-url="fallbackRecordUrl"
      :fallback-label="isPantry ? '在新标签页打开常备食品' : '在新标签页打开最新菜谱'"
      @close="diffOpen = false"
      @retry-load="openConflictDiff"
      @use-server="useServerVersion"
      @keep-local="keepLocalAndAlign"
    />

    <!-- Modal 4: Leave Confirmation -->
    <Modal v-if="leaveTo" title="暂时离开？" compact sheet @close="leaveTo = ''">
      <p>
        文字和已上传的照片已保留为草稿。{{
          photosBusy
            ? "尚未完成上传的照片需要重新选择。"
            : "下次打开可以继续编辑。"
        }}
      </p>
      <div class="modal-actions">
        <button type="button" class="btn secondary" @click="leaveTo = ''">
          继续编辑
        </button>
        <button
          type="button"
          class="btn primary"
          @click="
            allowLeave = true;
            router.push(leaveTo);
          "
        >
          保留草稿并离开
        </button>
      </div>
    </Modal>
  </div>
</template>
