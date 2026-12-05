<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { type Entry, today } from "../types";
import { addDaysISO, SHELF_LIFE_PRESETS } from "../editorUtils";
import Modal from "./Modal.vue";

const props = defineProps<{
  entry: Entry;
  busy?: boolean;
}>();

const emit = defineEmits<{
  close: [];
  submit: [
    payload: { delta: number; expiryDate?: string; purchaseDate?: string },
  ];
}>();

const delta = ref(props.entry.quantity === 0 ? 2 : 1);
const selectedDays = ref<number | null>(null);

watch(
  () => props.entry.id,
  () => {
    delta.value = props.entry.quantity === 0 ? 2 : 1;
    selectedDays.value = null;
  },
);

const unitLabel = computed(() => props.entry.unit || "份");

const subtitle = computed(
  () =>
    `当前库存 ${props.entry.quantity} ${unitLabel.value} · ${props.entry.location || "未记存放位置"}`,
);

const previewExpiry = computed(() =>
  selectedDays.value ? addDaysISO(today(), selectedDays.value) : "",
);

function bump(step: number) {
  const maxAdd = Math.max(1, 9999 - props.entry.quantity);
  delta.value = Math.max(1, Math.min(maxAdd, delta.value + step));
}

function toggleDays(days: number) {
  selectedDays.value = selectedDays.value === days ? null : days;
}

function submit() {
  const payload: {
    delta: number;
    expiryDate?: string;
    purchaseDate?: string;
  } = {
    delta: delta.value,
  };
  const todayStr = today();
  if (previewExpiry.value) {
    payload.expiryDate = previewExpiry.value;
    payload.purchaseDate = todayStr;
  } else if (!props.entry.expiryDate || props.entry.expiryDate >= todayStr) {
    payload.purchaseDate = todayStr;
  }
  emit("submit", payload);
}
</script>

<template>
  <Modal
    :title="entry.name"
    :subtitle="subtitle"
    compact
    sheet
    @close="emit('close')"
  >
    <div class="pr-restock-body">
      <div class="pr-restock-section">
        <div class="pr-restock-label">本次补入数量</div>
        <div class="pr-restock-stepper">
          <button
            type="button"
            class="pr-step-btn"
            aria-label="减少补货数量"
            :disabled="busy || delta <= 1"
            @click="bump(-1)"
          >
            −
          </button>
          <div class="pr-restock-readout rb-num">
            <span class="pr-restock-plus">+</span>
            <strong class="rb-serif">{{ delta }}</strong>
            <span>{{ unitLabel }}</span>
          </div>
          <button
            type="button"
            class="pr-step-btn"
            aria-label="增加补货数量"
            :disabled="busy"
            @click="bump(1)"
          >
            +
          </button>
        </div>

        <div class="pr-restock-quick">
          <button
            v-for="n in [1, 2, 3, 5]"
            :key="n"
            type="button"
            class="pr-quick-chip rb-num"
            :class="{ active: delta === n }"
            @click="delta = n"
          >
            +{{ n }}
          </button>
        </div>
      </div>

      <div class="pr-restock-section">
        <div class="pr-restock-head">
          <span class="pr-restock-label">顺手更新新批次保质期（可选）</span>
          <span
            class="pr-restock-preview rb-num"
            :class="{ active: !!previewExpiry }"
          >
            {{
              previewExpiry ? `新到期日：${previewExpiry}` : "保持原到期日"
            }}
          </span>
        </div>

        <div class="pr-shelf-chips">
          <button
            v-for="preset in SHELF_LIFE_PRESETS"
            :key="preset.days"
            type="button"
            class="pr-shelf-chip"
            :class="{ active: selectedDays === preset.days }"
            :aria-pressed="selectedDays === preset.days"
            @click="toggleDays(preset.days)"
          >
            {{ preset.label }}
          </button>
        </div>
      </div>

      <div class="modal-actions">
        <button
          type="button"
          class="btn secondary"
          :disabled="busy"
          @click="emit('close')"
        >
          取消
        </button>
        <button
          type="button"
          class="btn primary"
          :disabled="busy"
          @click="submit"
        >
          {{ busy ? "正在入库…" : `确认补入 +${delta} ${unitLabel}` }}
        </button>
      </div>
    </div>
  </Modal>
</template>
