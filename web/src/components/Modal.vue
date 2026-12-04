<script lang="ts">
// Shared open-modal counter so nested modals (e.g. photo preview inside log modal)
// keep body scroll locked until the last modal closes.
let openModalCount = 0;
let savedBodyOverflow = "";
</script>

<script setup lang="ts">
import { onMounted, onBeforeUnmount, ref } from "vue";
import Icon from "./Icon.vue";

defineProps<{
  title: string;
  subtitle?: string;
  wide?: boolean;
  compact?: boolean;
  sheet?: boolean;
}>();

const emit = defineEmits<{ close: [] }>();
const dialog = ref<HTMLDialogElement>();
let previous: HTMLElement | null = null;

onMounted(() => {
  previous = document.activeElement as HTMLElement | null;
  if (openModalCount === 0) {
    savedBodyOverflow = document.body.style.overflow;
    document.body.style.overflow = "hidden";
  }
  openModalCount++;
  dialog.value?.showModal();
});

onBeforeUnmount(() => {
  openModalCount = Math.max(0, openModalCount - 1);
  if (openModalCount === 0) {
    document.body.style.overflow = savedBodyOverflow;
  }
  if (previous && document.contains(previous)) {
    previous.focus();
  }
});
</script>

<template>
  <dialog
    ref="dialog"
    class="modal"
    :class="{ wide, compact, sheet }"
    @cancel.prevent="emit('close')"
    @click="$event.target === dialog && emit('close')"
  >
    <div class="modal-inner">
      <div v-if="sheet" class="modal-handle" aria-hidden="true" />
      <header class="modal-head">
        <div class="modal-head-text">
          <h2>{{ title }}</h2>
          <p v-if="subtitle" class="modal-subtitle">{{ subtitle }}</p>
        </div>
        <button
          type="button"
          class="icon-btn"
          aria-label="关闭"
          @click="emit('close')"
        >
          <Icon name="close" />
        </button>
      </header>
      <slot />
    </div>
  </dialog>
</template>
