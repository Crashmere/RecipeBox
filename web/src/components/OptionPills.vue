<script setup lang="ts">
import { computed, nextTick, ref } from "vue";
import Icon from "./Icon.vue";
import { addOptionItem, optionsState, removeOptionItem } from "../options";
import type { OptionKey } from "../types";

const props = withDefaults(
  defineProps<{
    optionKey: OptionKey;
    label: string;
    modelValue?: string;
    tone?: "red" | "sage";
    allowEmpty?: boolean;
    maxLength?: number;
    placeholder?: string;
    disabled?: boolean;
    compact?: boolean;
  }>(),
  {
    modelValue: undefined,
    tone: "red",
    allowEmpty: false,
    maxLength: 40,
    placeholder: "输入新选项",
    disabled: false,
    compact: false,
  },
);

const emit = defineEmits<{
  "update:modelValue": [value: string];
  select: [value: string];
}>();

const managing = ref(false);
const adding = ref(false);
const draft = ref("");
const saving = ref(false);
const addInput = ref<HTMLInputElement>();

const items = computed(() => {
  const list = optionsState.value[props.optionKey] || [];
  const cur = (props.modelValue || "").trim();
  if (cur && !list.includes(cur)) {
    return [cur, ...list];
  }
  return list;
});

function isSelected(item: string): boolean {
  return props.modelValue !== undefined && props.modelValue === item;
}

function onPillClick(item: string) {
  if (props.disabled || saving.value) return;
  if (managing.value) {
    removeItem(item);
    return;
  }
  if (props.modelValue === undefined) {
    emit("select", item);
    return;
  }
  if (props.allowEmpty && props.modelValue === item) {
    emit("update:modelValue", "");
  } else {
    emit("update:modelValue", item);
  }
}

async function openAdd() {
  adding.value = true;
  await nextTick();
  addInput.value?.focus();
}

async function submitAdd() {
  const val = draft.value.trim();
  if (!val || saving.value) {
    if (!val) adding.value = false;
    return;
  }
  saving.value = true;
  try {
    await addOptionItem(props.optionKey, val);
    if (props.modelValue !== undefined) {
      emit("update:modelValue", val);
    } else {
      emit("select", val);
    }
    draft.value = "";
    adding.value = false;
  } finally {
    saving.value = false;
  }
}

async function removeItem(item: string) {
  if (saving.value) return;
  saving.value = true;
  try {
    await removeOptionItem(props.optionKey, item);
  } finally {
    saving.value = false;
  }
}
</script>

<template>
  <div class="opt-block" :class="{ 'is-compact': compact }">
    <div class="ed-subblock-head">
      <span class="ed-label">{{ label }}</span>
      <button
        type="button"
        class="text-btn ed-inline-toggle"
        :disabled="disabled || saving"
        @click="managing = !managing"
      >
        {{ managing ? "完成管理" : "管理选项" }}
      </button>
    </div>

    <div class="ed-pill-group">
      <button
        v-for="item in items"
        :key="item"
        type="button"
        class="ed-pill"
        :class="{
          'is-active': !managing && isSelected(item) && tone === 'red',
          'is-active-sage': !managing && isSelected(item) && tone === 'sage',
          'is-managing': managing,
        }"
        :aria-pressed="!managing && props.modelValue !== undefined ? isSelected(item) : undefined"
        :aria-label="managing ? '删除选项 ' + item : item"
        :disabled="disabled || saving"
        @click="onPillClick(item)"
      >
        <span>{{ item }}</span>
        <Icon v-if="managing" name="close" :size="13" />
      </button>

      <button
        v-if="!adding"
        type="button"
        class="ed-pill is-dashed"
        :disabled="disabled || saving"
        @click="openAdd"
      >
        <Icon name="plus" :size="13" />
        <span>新增</span>
      </button>
    </div>

    <div v-if="adding" class="opt-add-row">
      <input
        ref="addInput"
        v-model="draft"
        :maxlength="maxLength"
        :placeholder="placeholder"
        :disabled="saving"
        @keydown.enter.prevent="submitAdd"
        @keydown.esc.prevent="adding = false"
      />
      <button
        type="button"
        class="btn secondary"
        :disabled="saving || !draft.trim()"
        @click="submitAdd"
      >
        添加
      </button>
      <button
        type="button"
        class="text-btn"
        :disabled="saving"
        @click="
          adding = false;
          draft = '';
        "
      >
        取消
      </button>
    </div>
  </div>
</template>
