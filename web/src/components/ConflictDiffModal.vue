<script setup lang="ts">
import { computed, ref } from "vue";
import { buildConflictDiffs } from "../editorUtils";
import type { Entry } from "../types";
import Icon from "./Icon.vue";
import Modal from "./Modal.vue";

const props = defineProps<{
  server: Entry | null;
  local: Entry;
  loading?: boolean;
  loadError?: string;
  fallbackUrl?: string;
  fallbackLabel?: string;
}>();

const emit = defineEmits<{
  close: [];
  useServer: [];
  keepLocal: [];
  retryLoad: [];
}>();

const onlyChanged = ref(true);

const allDiffs = computed(() =>
  props.server ? buildConflictDiffs(props.server, props.local) : [],
);

const changedCount = computed(
  () => allDiffs.value.filter((d) => d.changed).length,
);

const visibleDiffs = computed(() => {
  if (!onlyChanged.value || changedCount.value === 0) return allDiffs.value;
  return allDiffs.value.filter((d) => d.changed);
});

const subtitleText = computed(() => {
  const kindLabel = props.local.kind === "pantry" ? "常备食品" : "家庭菜谱";
  if (props.server) {
    return `${kindLabel} · 服务器最新版本 v${props.server.revision}`;
  }
  return `${kindLabel} · 版本核对`;
});
</script>

<template>
  <Modal
    title="核对版本差异"
    :subtitle="subtitleText"
    wide
    sheet
    @close="emit('close')"
  >
    <div class="ed-diff-shell">
      <div class="ed-diff-banner">
        <Icon name="alert" :size="18" />
        <p>
          服务器上的记录已在另一台设备上更新。你的本机输入已完整保留，请核对差异后选择恢复方式。
        </p>
      </div>

      <div v-if="loading" class="ed-diff-state">正在读取服务器最新版本…</div>

      <div v-else-if="loadError" class="notice error">
        {{ loadError }}
        <button type="button" class="btn secondary" @click="emit('retryLoad')">
          重试读取
        </button>
      </div>

      <template v-else-if="server">
        <div class="ed-diff-toolbar">
          <div class="ed-diff-tabs">
            <button
              type="button"
              class="chip"
              :class="{ active: onlyChanged }"
              @click="onlyChanged = true"
            >
              仅看差异项 ({{ changedCount }})
            </button>
            <button
              type="button"
              class="chip"
              :class="{ active: !onlyChanged }"
              @click="onlyChanged = false"
            >
              全部字段 ({{ allDiffs.length }})
            </button>
          </div>
          <a
            v-if="fallbackUrl"
            class="text-btn"
            :href="fallbackUrl"
            target="_blank"
            rel="noopener"
          >
            {{ fallbackLabel || "在新标签页打开最新记录" }}
          </a>
        </div>

        <div class="ed-diff-list">
          <div
            v-for="row in visibleDiffs"
            :key="row.key"
            class="ed-diff-card"
            :class="{ 'is-changed': row.changed }"
          >
            <div class="ed-diff-card-head">
              <span>{{ row.label }}</span>
              <span class="ed-diff-badge">
                {{ row.changed ? "有差异" : "一致" }}
              </span>
            </div>
            <div class="ed-diff-cols">
              <div class="ed-diff-col is-server">
                <div class="ed-diff-col-label">
                  服务器最新 (v{{ server.revision }})
                </div>
                <div class="ed-diff-col-val">{{ row.serverText }}</div>
              </div>
              <div class="ed-diff-col is-local">
                <div class="ed-diff-col-label">本机草稿</div>
                <div class="ed-diff-col-val">{{ row.localText }}</div>
              </div>
            </div>
          </div>
        </div>
      </template>

      <div class="modal-actions ed-diff-actions">
        <button type="button" class="btn secondary" @click="emit('close')">
          返回编辑
        </button>
        <button
          v-if="server"
          type="button"
          class="btn secondary"
          @click="emit('useServer')"
        >
          放弃草稿，采用服务器最新
        </button>
        <button
          v-if="server"
          type="button"
          class="btn primary"
          @click="emit('keepLocal')"
        >
          保留本机草稿并对齐 v{{ server.revision }}
        </button>
      </div>
    </div>
  </Modal>
</template>
