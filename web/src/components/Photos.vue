<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from "vue";
import { media, notify, uid } from "../api";
import { indexCardStyle } from "../categoryStyle";
import Icon from "./Icon.vue";
import PhotoLightbox, { type LightboxItem } from "./PhotoLightbox.vue";

const MAX_PHOTOS = 10;
const MAX_BYTES = 25 * 1024 * 1024;

const props = defineProps<{
  modelValue: string[];
  cooking?: boolean;
  kind?: "recipe" | "pantry";
  variant?: "hero" | "card" | "compact";
  category?: string;
  title?: string;
}>();

const emit = defineEmits<{
  "update:modelValue": [string[]];
  busy: [boolean];
}>();

type PendingUpload = {
  key: string;
  file: File;
  preview: string;
  error: string;
  progress: number;
};

const pending = ref<PendingUpload[]>([]);
const active = ref(false);
const lightboxIndex = ref<number | null>(null);
const dragDepth = ref(0);
const input = ref<HTMLInputElement>();
const camera = ref<HTMLInputElement>();

const isCooking = computed(() => Boolean(props.cooking));
const isPantry = computed(() => props.kind === "pantry");
const resolvedVariant = computed(() =>
  props.variant ||
  (props.cooking ? "compact" : props.kind === "pantry" ? "card" : "hero"),
);

const totalCount = computed(() => props.modelValue.length + pending.value.length);
const canAddMore = computed(() => totalCount.value < MAX_PHOTOS);
const dragging = computed(() => dragDepth.value > 0);

const categoryStyle = computed(() => indexCardStyle(props.category || ""));

const photoAlt = computed(() =>
  isCooking.value
    ? "下厨照片"
    : isPantry.value
      ? "食品包装照片"
      : "菜谱照片",
);

const emptyPrompt = computed(() => {
  if (props.modelValue.length) {
    return isPantry.value
      ? "再拍一张配料表或保质期标签"
      : isCooking.value
        ? "再留一张这次下厨的照片"
        : "拖放照片到此处，或继续添加更多瞬间";
  }
  return isCooking.value
    ? "给这次下厨留一张照片"
    : isPantry.value
      ? "拍一张食品包装或保质期标签"
      : "给这道菜留一张成品照";
});

const lightboxItems = computed<LightboxItem[]>(() => {
  const baseName = props.title?.trim();
  return props.modelValue.map((id, i) => {
    const roleLabel = isCooking.value
      ? `下厨留影 ${i + 1}`
      : isPantry.value
        ? i === 0
          ? "包装封面"
          : `包装照片 ${i + 1}`
        : i === 0
          ? "封面成品"
          : `美味瞬间 ${i + 1}`;
    return {
      url: media(id),
      thumbUrl: media(id, true),
      caption: baseName ? `${baseName} · ${roleLabel}` : roleLabel,
    };
  });
});

watch(
  [pending, active],
  () => emit("busy", pending.value.length > 0 || active.value),
  { deep: true },
);

async function send(p: PendingUpload) {
  p.error = "";
  active.value = true;
  try {
    const m = await new Promise<{ id: string }>((resolve, reject) => {
      const x = new XMLHttpRequest();
      x.open("POST", import.meta.env.BASE_URL + "api/uploads");
      x.setRequestHeader("Idempotency-Key", p.key);
      x.timeout = 120000;
      x.upload.onprogress = (e) => {
        if (e.lengthComputable) {
          p.progress = Math.round((e.loaded / e.total) * 95);
        }
      };
      x.onload = () => {
        let data: { id?: string; message?: string } | undefined;
        try {
          data = JSON.parse(x.responseText);
        } catch {}
        if (x.status >= 200 && x.status < 300 && data?.id) {
          resolve({ id: data.id });
        } else {
          reject(new Error(data?.message || "上传失败，请重试"));
        }
      };
      x.onerror = () => reject(new Error("连接中断，点击重试"));
      x.ontimeout = () => reject(new Error("上传超时，点击重试"));
      x.send(p.file);
    });
    emit("update:modelValue", [...props.modelValue, m.id]);
    pending.value = pending.value.filter((x) => x.key !== p.key);
    URL.revokeObjectURL(p.preview);
  } catch (e) {
    p.error = (e as Error).message;
  } finally {
    active.value = false;
  }
}

async function enqueueFiles(files: File[]) {
  if (!files.length) return;
  const remaining = MAX_PHOTOS - totalCount.value;
  if (remaining <= 0) {
    notify(`最多保留 ${MAX_PHOTOS} 张照片，移除旧照片后可继续添加`);
    return;
  }
  const accepted = files.slice(0, remaining);
  if (files.length > remaining) {
    notify(`最多保留 ${MAX_PHOTOS} 张照片，超出的照片已略过`);
  }
  for (const f of accepted) {
    const item: PendingUpload = {
      file: f,
      key: uid(),
      preview: URL.createObjectURL(f),
      error: "",
      progress: 0,
    };
    pending.value.push(item);
    const liveItem = pending.value[pending.value.length - 1];
    if (f.size > MAX_BYTES) {
      liveItem.error = "超过 25 MB，请移除后换一张";
    } else {
      await send(liveItem);
    }
  }
}

async function select(event: Event) {
  const el = event.target as HTMLInputElement;
  const files = Array.from(el.files || []);
  el.value = "";
  await enqueueFiles(files);
}

function onDragEnter(e: DragEvent) {
  if (!e.dataTransfer?.types?.includes("Files")) return;
  dragDepth.value++;
}

function onDragOver(e: DragEvent) {
  if (!e.dataTransfer?.types?.includes("Files")) return;
  e.preventDefault();
}

function onDragLeave() {
  if (dragDepth.value > 0) dragDepth.value--;
}

async function onDrop(e: DragEvent) {
  dragDepth.value = 0;
  const files = Array.from(e.dataTransfer?.files || []).filter(
    (f) => !f.type || f.type.startsWith("image/") || /\.(heic|heif)$/i.test(f.name),
  );
  if (files.length) {
    await enqueueFiles(files);
  }
}

function removePending(p: PendingUpload) {
  pending.value = pending.value.filter((x) => x.key !== p.key);
  URL.revokeObjectURL(p.preview);
}

function setCover(i: number) {
  if (i <= 0 || i >= props.modelValue.length) return;
  const next = [...props.modelValue];
  const [picked] = next.splice(i, 1);
  next.unshift(picked);
  emit("update:modelValue", next);
  notify("已设为封面照");
}

function movePhoto(i: number, delta: -1 | 1) {
  const target = i + delta;
  if (target < 0 || target >= props.modelValue.length) return;
  const next = [...props.modelValue];
  [next[i], next[target]] = [next[target], next[i]];
  emit("update:modelValue", next);
}

function removePhoto(id: string) {
  emit(
    "update:modelValue",
    props.modelValue.filter((x) => x !== id),
  );
}

onBeforeUnmount(() => {
  pending.value.forEach((p) => URL.revokeObjectURL(p.preview));
});
</script>

<template>
  <div
    class="ed-photos"
    :class="[
      `is-${resolvedVariant}`,
      { 'is-dragging': dragging, 'is-pantry': isPantry },
    ]"
    @dragenter.prevent="onDragEnter"
    @dragover="onDragOver"
    @dragleave="onDragLeave"
    @drop.prevent="onDrop"
  >
    <!-- Variant 1: Recipe WYSIWYG Hero Stage + Embedded Filmstrip -->
    <template v-if="resolvedVariant === 'hero'">
      <div
        class="ed-hero-stage"
        :style="
          !modelValue.length
            ? {
                '--idx-bg': categoryStyle.bg,
                '--idx-accent': categoryStyle.accent,
              }
            : undefined
        "
      >
        <template v-if="modelValue.length">
          <button
            type="button"
            class="ed-hero-cover-btn"
            aria-label="点击查看大图"
            @click="lightboxIndex = 0"
          >
            <img :src="media(modelValue[0])" :alt="photoAlt" />
          </button>
          <div class="ed-hero-scrim" aria-hidden="true" />
          <div class="ed-hero-badges">
            <span class="ed-hero-pill is-cover">★ 当前封面</span>
            <button
              type="button"
              class="ed-hero-pill is-zoom"
              @click="lightboxIndex = 0"
            >
              <span class="rb-num">{{ totalCount }} / {{ MAX_PHOTOS }} 张</span>
              <span>· 大图预览</span>
            </button>
          </div>
        </template>

        <div v-else class="ed-hero-empty">
          <div class="ed-hero-empty-top">
            <span class="ed-hero-kicker">{{ categoryStyle.kicker }}</span>
            <span class="ed-hero-index-badge">无图索引卡预览</span>
          </div>
          <div class="ed-hero-empty-body">
            <div class="ed-hero-index-bar" aria-hidden="true" />
            <div class="ed-hero-empty-title rb-serif">
              {{ title?.trim() || "未命名菜谱" }}
            </div>
            <p class="ed-hero-empty-hint">
              不传照片也会自动生成这张分类索引卡；或拖放、拍摄一道菜的美味瞬间
            </p>
            <div class="ed-hero-empty-actions">
              <button
                type="button"
                class="btn secondary"
                :disabled="active"
                @click="input?.click()"
              >
                <Icon name="image" :size="16" />从相册选择
              </button>
              <button
                type="button"
                class="btn secondary"
                :disabled="active"
                @click="camera?.click()"
              >
                <Icon name="camera" :size="16" />拍照
              </button>
            </div>
          </div>
        </div>
      </div>

      <!-- Embedded Filmstrip -->
      <div class="ed-filmstrip" role="region" aria-label="菜谱照片胶片条">
        <div
          v-for="(id, i) in modelValue"
          :key="id"
          class="ed-film-card"
          :class="{ 'is-cover': i === 0 }"
        >
          <button
            type="button"
            class="ed-film-thumb"
            :aria-label="'预览第 ' + (i + 1) + ' 张照片'"
            @click="lightboxIndex = i"
          >
            <img :src="media(id, true)" :alt="photoAlt" />
            <span v-if="i === 0" class="ed-film-tag">封面</span>
            <span v-else class="ed-film-num rb-num">#{{ i + 1 }}</span>
          </button>
          <div class="ed-film-actions">
            <button
              v-if="i > 0"
              type="button"
              class="ed-film-btn is-cover-act"
              @click="setCover(i)"
            >
              设封面
            </button>
            <span v-else class="ed-film-btn is-static">首图</span>

            <button
              v-if="modelValue.length > 1"
              type="button"
              class="ed-film-btn"
              :aria-label="
                i === modelValue.length - 1
                  ? '前移第 ' + (i + 1) + ' 张照片'
                  : '后移第 ' + (i + 1) + ' 张照片'
              "
              @click="movePhoto(i, i === modelValue.length - 1 ? -1 : 1)"
            >
              <Icon
                :name="i === modelValue.length - 1 ? 'chevronLeft' : 'chevronRight'"
                :size="15"
              />
            </button>

            <button
              type="button"
              class="ed-film-btn is-remove"
              :aria-label="'移除照片 ' + (i + 1)"
              @click="removePhoto(id)"
            >
              <Icon name="close" :size="15" />
            </button>
          </div>
        </div>

        <div v-for="p in pending" :key="p.key" class="ed-film-card is-pending">
          <div class="ed-film-thumb">
            <img :src="p.preview" alt="待上传照片" />
            <div class="ed-upload-overlay">
              <span class="rb-num">
                {{ p.error ? "上传中断" : p.progress + "%" }}
              </span>
              <div v-if="!p.error" class="ed-upload-bar">
                <div
                  class="ed-upload-bar-fill"
                  :style="{ width: p.progress + '%' }"
                />
              </div>
            </div>
          </div>
          <div class="ed-film-actions" :class="{ 'is-error': p.error }">
            <template v-if="p.error">
              <button
                type="button"
                class="ed-film-btn is-cover-act"
                :disabled="active"
                @click="send(p)"
              >
                重试
              </button>
              <button
                type="button"
                class="ed-film-btn is-remove"
                @click="removePending(p)"
              >
                移除
              </button>
            </template>
            <span v-else class="ed-film-btn is-static">处理中…</span>
          </div>
        </div>

        <div v-if="canAddMore" class="ed-film-add-group">
          <button
            type="button"
            class="ed-film-add"
            :disabled="active"
            @click="input?.click()"
          >
            <Icon name="plus" :size="17" />
            <span>加图</span>
            <small class="rb-num">{{ totalCount }}/{{ MAX_PHOTOS }}</small>
          </button>
          <button
            type="button"
            class="ed-film-add is-camera"
            :disabled="active"
            aria-label="拍照上传"
            @click="camera?.click()"
          >
            <Icon name="camera" :size="17" />
            <span>拍照</span>
          </button>
        </div>
      </div>
    </template>

    <!-- Variant 2 & 3: Card (Pantry) & Compact (CookLogModal) -->
    <template v-else>
      <div class="ed-photo-head" v-if="resolvedVariant === 'card'">
        <span class="ed-photo-label">
          <Icon name="camera" :size="16" />食品包装照片
        </span>
        <span class="ed-photo-count rb-num">{{ totalCount }} / {{ MAX_PHOTOS }} 张</span>
      </div>

      <div
        v-if="modelValue.length || pending.length"
        class="ed-photo-grid"
        :class="{ 'is-compact': resolvedVariant === 'compact' }"
      >
        <div
          v-for="(id, i) in modelValue"
          :key="id"
          class="ed-photo-tile"
          :class="{ 'is-cover': !isCooking && i === 0 }"
        >
          <button
            type="button"
            class="ed-photo-preview"
            :aria-label="'预览第 ' + (i + 1) + ' 张照片'"
            @click="lightboxIndex = i"
          >
            <img :src="media(id, true)" :alt="photoAlt" />
            <span v-if="!isCooking && i === 0" class="ed-cover-tag">封面</span>
          </button>
          <div class="ed-photo-actions">
            <button
              v-if="!isCooking && i > 0"
              type="button"
              class="ed-photo-act is-primary"
              @click="setCover(i)"
            >
              设封面
            </button>
            <span v-else-if="!isCooking" class="ed-photo-act is-static">首图</span>

            <button
              v-if="modelValue.length > 1"
              type="button"
              class="ed-photo-act"
              :aria-label="
                i === modelValue.length - 1
                  ? '前移第 ' + (i + 1) + ' 张照片'
                  : '后移第 ' + (i + 1) + ' 张照片'
              "
              @click="movePhoto(i, i === modelValue.length - 1 ? -1 : 1)"
            >
              <Icon
                :name="i === modelValue.length - 1 ? 'chevronLeft' : 'chevronRight'"
                :size="15"
              />
            </button>

            <button
              type="button"
              class="ed-photo-act is-remove"
              :aria-label="'移除照片 ' + (i + 1)"
              @click="removePhoto(id)"
            >
              <Icon name="close" :size="15" />
            </button>
          </div>
        </div>

        <div v-for="p in pending" :key="p.key" class="ed-photo-tile is-pending">
          <div class="ed-photo-preview">
            <img :src="p.preview" alt="待上传照片" />
            <div class="ed-upload-overlay">
              <span class="rb-num">{{ p.error || "上传中 " + p.progress + "%" }}</span>
              <div v-if="!p.error" class="ed-upload-bar">
                <div
                  class="ed-upload-bar-fill"
                  :style="{ width: p.progress + '%' }"
                />
              </div>
            </div>
          </div>
          <div v-if="p.error" class="ed-photo-actions is-error">
            <button
              type="button"
              class="ed-photo-act is-primary"
              :disabled="active"
              @click="send(p)"
            >
              重试
            </button>
            <button
              type="button"
              class="ed-photo-act is-remove"
              @click="removePending(p)"
            >
              移除
            </button>
          </div>
        </div>
      </div>

      <div v-if="canAddMore" class="ed-upload-zone">
        <Icon name="image" :size="26" />
        <p>{{ emptyPrompt }}</p>
        <div class="ed-upload-btns">
          <button
            type="button"
            class="btn secondary"
            :disabled="active"
            @click="input?.click()"
          >
            <Icon name="image" :size="16" />从相册选择
          </button>
          <button
            type="button"
            class="btn secondary"
            :disabled="active"
            @click="camera?.click()"
          >
            <Icon name="camera" :size="16" />拍照
          </button>
        </div>
        <small class="rb-num">
          已选 {{ totalCount }} / {{ MAX_PHOTOS }} 张 · 支持 JPG / PNG / WebP / HEIC · 每张 ≤ 25 MB
        </small>
      </div>
    </template>

    <input
      ref="input"
      type="file"
      accept="image/jpeg,image/png,image/webp,image/heic,image/heif,.heic,.heif"
      multiple
      hidden
      @change="select"
    />
    <input
      ref="camera"
      type="file"
      accept="image/*"
      capture="environment"
      hidden
      @change="select"
    />

    <PhotoLightbox
      v-if="lightboxIndex !== null && lightboxItems.length"
      :items="lightboxItems"
      :initial-index="lightboxIndex"
      @close="lightboxIndex = null"
    />
  </div>
</template>
