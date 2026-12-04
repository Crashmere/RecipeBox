<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from "vue";
import Icon from "./Icon.vue";
import { lockBodyScroll, unlockBodyScroll } from "../scrollLock";

export interface LightboxItem {
  url: string;
  thumbUrl: string;
  caption: string;
}

const props = defineProps<{
  items: LightboxItem[];
  initialIndex?: number;
}>();

const emit = defineEmits<{ close: [] }>();
const dialog = ref<HTMLDialogElement>();
const index = ref(
  Math.max(0, Math.min(props.items.length - 1, props.initialIndex ?? 0)),
);

let previous: HTMLElement | null = null;
let touchStartX = 0;
let touchStartY = 0;

function step(delta: number) {
  if (props.items.length <= 1) return;
  index.value = (index.value + delta + props.items.length) % props.items.length;
}

function onKeydown(e: KeyboardEvent) {
  if (e.isComposing || e.keyCode === 229) return;
  if (e.key === "ArrowRight") {
    e.preventDefault();
    step(1);
  } else if (e.key === "ArrowLeft") {
    e.preventDefault();
    step(-1);
  }
}

function onTouchStart(e: TouchEvent) {
  if (e.touches.length !== 1) return;
  touchStartX = e.touches[0].clientX;
  touchStartY = e.touches[0].clientY;
}

function onTouchEnd(e: TouchEvent) {
  if (e.changedTouches.length !== 1) return;
  const dx = e.changedTouches[0].clientX - touchStartX;
  const dy = e.changedTouches[0].clientY - touchStartY;
  if (Math.abs(dx) > 50 && Math.abs(dx) > Math.abs(dy) * 1.2) {
    step(dx < 0 ? 1 : -1);
  }
}

onMounted(() => {
  previous = document.activeElement as HTMLElement | null;
  lockBodyScroll();
  dialog.value?.showModal();
  window.addEventListener("keydown", onKeydown);
});

onBeforeUnmount(() => {
  window.removeEventListener("keydown", onKeydown);
  unlockBodyScroll();
  if (previous && document.contains(previous)) {
    previous.focus();
  }
});
</script>

<template>
  <dialog
    ref="dialog"
    class="dt-lightbox"
    aria-label="照片灯箱"
    @cancel.prevent="emit('close')"
    @click="($event.target === dialog || ($event.target as HTMLElement)?.classList.contains('dt-lightbox-stage')) && emit('close')"
  >
    <div class="dt-lightbox-shell">
      <header class="dt-lightbox-head">
        <span class="dt-lightbox-badge rb-num">
          {{ index + 1 }} / {{ items.length }}
          <template v-if="items[index]?.caption"> · {{ items[index].caption }}</template>
        </span>
        <button
          type="button"
          class="dt-lightbox-btn"
          aria-label="关闭灯箱"
          @click="emit('close')"
        >
          <Icon name="close" :size="20" />
        </button>
      </header>

      <div
        class="dt-lightbox-stage"
        @touchstart.passive="onTouchStart"
        @touchend.passive="onTouchEnd"
      >
        <button
          v-if="items.length > 1"
          type="button"
          class="dt-lightbox-btn dt-lightbox-arrow"
          aria-label="上一张照片"
          @click.stop="step(-1)"
        >
          <Icon name="arrow" :size="20" />
        </button>

        <img
          v-if="items[index]"
          :src="items[index].url"
          :alt="items[index].caption || '菜品照片'"
          class="dt-lightbox-img"
        />

        <button
          v-if="items.length > 1"
          type="button"
          class="dt-lightbox-btn dt-lightbox-arrow"
          aria-label="下一张照片"
          @click.stop="step(1)"
        >
          <Icon name="arrowRight" :size="20" />
        </button>
      </div>

      <div v-if="items.length > 1" class="dt-lightbox-thumbs">
        <button
          v-for="(item, i) in items"
          :key="item.url"
          type="button"
          class="dt-lightbox-thumb"
          :class="{ active: i === index }"
          :aria-label="'查看第 ' + (i + 1) + ' 张照片'"
          @click="index = i"
        >
          <img :src="item.thumbUrl" :alt="item.caption || '缩略图'" />
        </button>
      </div>
    </div>
  </dialog>
</template>
