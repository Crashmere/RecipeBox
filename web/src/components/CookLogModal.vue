<script setup lang="ts">
import { ref, watch } from "vue";
import type { CookLog } from "../types";
import Icon from "./Icon.vue";
import Modal from "./Modal.vue";
import Photos from "./Photos.vue";

const FLAVOR_PROMPTS = [
  "味道刚刚好",
  "下次少放点盐",
  "火候完美",
  "家人光盘",
  "汤汁浓郁",
];

const props = defineProps<{
  recipeName: string;
  initialLog: CookLog & { photoIds: string[] };
  busy: boolean;
  error: string;
}>();

const emit = defineEmits<{
  close: [];
  save: [log: CookLog & { photoIds: string[] }];
}>();

const draft = ref<CookLog & { photoIds: string[] }>({
  ...props.initialLog,
  photoIds: [...(props.initialLog.photoIds || [])],
});
const photosBusy = ref(false);

watch(
  () => props.initialLog,
  (val) => {
    draft.value = {
      ...val,
      photoIds: [...(val.photoIds || [])],
    };
  },
);

function appendPrompt(phrase: string) {
  const cur = draft.value.note.trim();
  draft.value.note = cur ? `${cur}，${phrase}` : phrase;
}

function handleClose() {
  if (props.busy || photosBusy.value) return;
  emit("close");
}

function submit() {
  if (props.busy || photosBusy.value) return;
  emit("save", {
    ...draft.value,
    photoIds: [...draft.value.photoIds],
  });
}
</script>

<template>
  <Modal
    :title="draft.id ? '修改下厨记录' : '今天，又做了这道菜'"
    :subtitle="recipeName"
    sheet
    @close="handleClose"
  >
    <form class="dt-log-form" @submit.prevent="submit">
      <p v-if="error" class="notice error" role="alert">{{ error }}</p>

      <fieldset class="log-fields" :disabled="busy">
        <div class="dt-log-meta-grid">
          <label class="field">
            下厨日期
            <span class="date-input">
              <input v-model="draft.date" type="date" required />
            </span>
          </label>

          <fieldset class="rating-field">
            <legend>这次味道怎么样？<span class="muted">选填</span></legend>
            <div class="rating-buttons">
              <button
                v-for="n in 5"
                :key="n"
                type="button"
                :aria-label="n + ' 星'"
                :aria-pressed="draft.rating === n"
                :class="{ selected: draft.rating >= n }"
                @click="draft.rating = draft.rating === n ? 0 : n"
              >
                <Icon name="star" :size="28" />
              </button>
            </div>
          </fieldset>
        </div>

        <div class="field">
          <span>下厨心得</span>
          <div class="dt-prompt-chips" aria-label="快捷心得短语">
            <button
              v-for="phrase in FLAVOR_PROMPTS"
              :key="phrase"
              type="button"
              class="dt-prompt-chip"
              @click="appendPrompt(phrase)"
            >
              + {{ phrase }}
            </button>
          </div>
          <textarea
            v-model="draft.note"
            rows="4"
            maxlength="4000"
            placeholder="今天少放了点盐，家里人都说刚刚好…"
          />
        </div>

        <section class="photo-field" aria-labelledby="log-photo-label">
          <span id="log-photo-label">
            这次下厨的照片 <span class="muted">选填</span>
          </span>
          <Photos
            v-model="draft.photoIds"
            cooking
            @busy="photosBusy = $event"
          />
        </section>

        <p v-if="photosBusy" class="muted small" role="status">
          照片上传成功后再保存；上传失败可以重试或移除。
        </p>
      </fieldset>

      <div class="modal-actions">
        <button
          type="button"
          class="btn secondary"
          :disabled="busy || photosBusy"
          @click="handleClose"
        >
          取消
        </button>
        <button type="submit" class="btn primary" :disabled="busy || photosBusy">
          {{
            busy ? "保存中…" : photosBusy ? "等待照片上传…" : "保存这次下厨"
          }}
        </button>
      </div>
    </form>
  </Modal>
</template>
