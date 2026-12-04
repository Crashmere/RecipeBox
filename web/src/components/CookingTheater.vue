<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import Icon from "./Icon.vue";
import type { Ingredient } from "../types";
import { lockBodyScroll, unlockBodyScroll } from "../scrollLock";
import { notify } from "../api";
import {
  formatCountdown,
  parseStepDuration,
  playTimerChime,
} from "../cookingUtils";

const THEME_KEY = "recipebox:theater:theme";

const props = defineProps<{
  recipeName: string;
  steps: string[];
  ingredients: Ingredient[];
  checkedIngredients: number[];
  initialStep?: number;
}>();

const emit = defineEmits<{
  close: [];
  toggleIngredient: [index: number];
  finish: [];
  stepChange: [step: number];
}>();

const dialog = ref<HTMLDialogElement>();
const step = ref(
  Math.max(0, Math.min(props.steps.length - 1, props.initialStep ?? 0)),
);

function loadTheme(): "warm" | "dark" {
  try {
    return localStorage.getItem(THEME_KEY) === "dark" ? "dark" : "warm";
  } catch {
    return "warm";
  }
}

const theme = ref<"warm" | "dark">(loadTheme());
const drawerOpen = ref(false);
const presetsOpen = ref(false);

// Wake Lock state
const wakeLockActive = ref(false);
let wakeLockSentinel: WakeLockSentinel | null = null;
let wantsWakeLock = true;

// Countdown timer state
const timerRemaining = ref(0);
const timerTotal = ref(0);
const timerLabel = ref("");
const timerRunning = ref(false);
let timerInterval: ReturnType<typeof setInterval> | undefined;

let previous: HTMLElement | null = null;
let touchStartX = 0;
let touchStartY = 0;

const detectedDuration = computed(() =>
  parseStepDuration(props.steps[step.value] || ""),
);

const isLast = computed(() => step.value >= props.steps.length - 1);

const progressPct = computed(() =>
  props.steps.length
    ? Math.round(((step.value + 1) / props.steps.length) * 100)
    : 100,
);

const nextPreview = computed(() => {
  if (isLast.value) return "";
  const next = (props.steps[step.value + 1] || "").trim();
  return next.length > 42 ? next.slice(0, 42) + "…" : next;
});

watch(theme, (val) => {
  try {
    localStorage.setItem(THEME_KEY, val);
  } catch {}
});

watch(step, (val) => {
  emit("stepChange", val);
  presetsOpen.value = false;
});

async function requestWakeLock(silent = true) {
  if (typeof navigator === "undefined" || !("wakeLock" in navigator)) {
    wakeLockActive.value = false;
    if (!silent) {
      notify("当前浏览器不支持屏幕常亮，请在系统设置中保持亮屏");
    }
    return;
  }
  try {
    wakeLockSentinel = await navigator.wakeLock.request("screen");
    wakeLockActive.value = true;
    wakeLockSentinel.addEventListener("release", () => {
      wakeLockActive.value = false;
    });
  } catch {
    wakeLockActive.value = false;
    if (!silent) {
      notify("暂无法开启屏幕常亮");
    }
  }
}

async function releaseWakeLock() {
  if (wakeLockSentinel) {
    try {
      await wakeLockSentinel.release();
    } catch {}
    wakeLockSentinel = null;
  }
  wakeLockActive.value = false;
}

function toggleWakeLock() {
  if (wakeLockActive.value) {
    wantsWakeLock = false;
    releaseWakeLock();
    notify("已关闭屏幕常亮");
  } else {
    wantsWakeLock = true;
    requestWakeLock(false);
  }
}

function onVisibilityChange() {
  if (document.visibilityState === "visible" && wantsWakeLock) {
    requestWakeLock(true);
  }
}

function startTimer(seconds: number, label: string) {
  clearInterval(timerInterval);
  timerTotal.value = seconds;
  timerRemaining.value = seconds;
  timerLabel.value = label;
  timerRunning.value = true;
  presetsOpen.value = false;
  timerInterval = setInterval(() => {
    if (!timerRunning.value) return;
    if (timerRemaining.value > 1) {
      timerRemaining.value--;
    } else {
      timerRemaining.value = 0;
      timerRunning.value = false;
      clearInterval(timerInterval);
      playTimerChime();
      notify(`「${timerLabel.value}」时间到！`);
    }
  }, 1000);
}

function addMinute() {
  if (timerTotal.value <= 0) return;
  timerRemaining.value += 60;
  timerTotal.value += 60;
}

function clearTimer() {
  clearInterval(timerInterval);
  timerRunning.value = false;
  timerRemaining.value = 0;
  timerTotal.value = 0;
  timerLabel.value = "";
}

function goStep(nextIdx: number) {
  if (!props.steps.length) return;
  step.value = Math.max(0, Math.min(props.steps.length - 1, nextIdx));
}

function onKeydown(e: KeyboardEvent) {
  if (e.isComposing || e.keyCode === 229) return;
  if (e.key === "Escape") {
    if (drawerOpen.value) {
      e.preventDefault();
      drawerOpen.value = false;
    } else {
      emit("close");
    }
    return;
  }
  if (e.key === "ArrowRight") {
    e.preventDefault();
    goStep(step.value + 1);
  } else if (e.key === "ArrowLeft") {
    e.preventDefault();
    goStep(step.value - 1);
  }
}

function onTouchStart(e: TouchEvent) {
  if (drawerOpen.value || e.touches.length !== 1) return;
  touchStartX = e.touches[0].clientX;
  touchStartY = e.touches[0].clientY;
}

function onTouchEnd(e: TouchEvent) {
  if (drawerOpen.value || e.changedTouches.length !== 1) return;
  const dx = e.changedTouches[0].clientX - touchStartX;
  const dy = e.changedTouches[0].clientY - touchStartY;
  if (Math.abs(dx) > 56 && Math.abs(dx) > Math.abs(dy) * 1.25) {
    goStep(step.value + (dx < 0 ? 1 : -1));
  }
}

onMounted(() => {
  previous = document.activeElement as HTMLElement | null;
  lockBodyScroll();
  dialog.value?.showModal();
  requestWakeLock(true);
  document.addEventListener("visibilitychange", onVisibilityChange);
  window.addEventListener("keydown", onKeydown);
});

onBeforeUnmount(() => {
  clearInterval(timerInterval);
  document.removeEventListener("visibilitychange", onVisibilityChange);
  window.removeEventListener("keydown", onKeydown);
  releaseWakeLock();
  unlockBodyScroll();
  if (previous && document.contains(previous)) {
    previous.focus();
  }
});
</script>

<template>
  <dialog
    ref="dialog"
    class="theater-dialog"
    :class="{ dark: theme === 'dark' }"
    aria-label="沉浸做菜模式"
    @cancel.prevent="
      if (drawerOpen) drawerOpen = false;
      else emit('close');
    "
  >
    <div class="theater-shell">
      <div class="theater-progress">
        <div
          class="theater-progress-fill"
          :style="{ width: progressPct + '%' }"
        />
      </div>

      <header class="theater-top">
        <div class="theater-meta">
          <span class="theater-step-kicker rb-num">
            STEP {{ step + 1 }} / {{ steps.length }}
          </span>
          <span class="theater-title">{{ recipeName }}</span>
        </div>

        <div class="theater-tools">
          <button
            type="button"
            class="theater-pill-btn"
            :class="{ active: wakeLockActive }"
            :aria-pressed="wakeLockActive"
            @click="toggleWakeLock"
          >
            <Icon name="sun" :size="15" />
            <span class="theater-hide-xs">{{
              wakeLockActive ? "屏幕常亮中" : "防息屏"
            }}</span>
          </button>

          <button
            type="button"
            class="theater-icon-btn"
            :aria-label="
              theme === 'dark' ? '切换为暖纸日间主题' : '切换为暗夜护眼主题'
            "
            @click="theme = theme === 'dark' ? 'warm' : 'dark'"
          >
            <Icon :name="theme === 'dark' ? 'sun' : 'moon'" :size="17" />
          </button>

          <button
            v-if="ingredients.length"
            type="button"
            class="theater-pill-btn"
            :class="{ primary: drawerOpen }"
            :aria-expanded="drawerOpen"
            @click="drawerOpen = !drawerOpen"
          >
            <Icon name="list" :size="15" />
            <span>查食材</span>
          </button>

          <button
            type="button"
            class="theater-icon-btn"
            aria-label="退出做菜模式"
            @click="emit('close')"
          >
            <Icon name="close" :size="20" />
          </button>
        </div>
      </header>

      <div v-if="timerTotal > 0" class="theater-timer-wrap">
        <div class="theater-timer-banner">
          <div class="theater-timer-info">
            <Icon name="clock" :size="18" />
            <span class="theater-timer-label">{{ timerLabel }}</span>
            <strong class="theater-timer-clock rb-num">{{
              formatCountdown(timerRemaining)
            }}</strong>
          </div>
          <div class="theater-timer-actions">
            <button
              type="button"
              class="theater-timer-btn"
              @click="timerRunning = !timerRunning"
            >
              <Icon :name="timerRunning ? 'pause' : 'play'" :size="14" />
              <span>{{ timerRunning ? "暂停" : "继续" }}</span>
            </button>
            <button type="button" class="theater-timer-btn" @click="addMinute">
              +1分
            </button>
            <button
              type="button"
              class="theater-timer-clear"
              @click="clearTimer"
            >
              清除
            </button>
          </div>
        </div>
      </div>

      <div
        class="theater-body"
        @touchstart.passive="onTouchStart"
        @touchend.passive="onTouchEnd"
      >
        <div class="theater-stage">
          <div class="theater-dots" role="tablist" aria-label="步骤导航">
            <button
              v-for="(_, i) in steps"
              :key="i"
              type="button"
              class="theater-dot"
              :class="{ active: i === step, passed: i < step }"
              :aria-label="'跳到第 ' + (i + 1) + ' 步'"
              @click="goStep(i)"
            />
          </div>

          <p class="theater-step-text">{{ steps[step] }}</p>

          <div class="theater-timer-controls">
            <button
              v-if="detectedDuration"
              type="button"
              class="theater-detect-btn"
              @click="
                startTimer(detectedDuration.seconds, detectedDuration.label)
              "
            >
              <Icon name="clock" :size="17" />
              <span>开启「{{ detectedDuration.label }}」倒计时</span>
            </button>

            <button
              type="button"
              class="theater-preset-toggle"
              @click="presetsOpen = !presetsOpen"
            >
              <Icon name="clock" :size="15" />
              <span>{{ presetsOpen ? "收起快捷计时" : "手动计时" }}</span>
            </button>
          </div>

          <div v-if="presetsOpen" class="theater-presets">
            <button
              v-for="m in [3, 5, 10, 15]"
              :key="m"
              type="button"
              class="theater-preset-chip rb-num"
              @click="startTimer(m * 60, `计时 ${m} 分钟`)"
            >
              {{ m }} 分钟
            </button>
          </div>

          <p v-if="nextPreview" class="theater-next-hint">
            下一步预告：{{ nextPreview }}
          </p>
        </div>

        <aside
          v-if="drawerOpen"
          class="theater-drawer"
          aria-label="食材用量速查"
        >
          <div class="theater-drawer-head">
            <h3 class="rb-serif">食材用量速查</h3>
            <button
              type="button"
              class="theater-icon-btn"
              aria-label="关闭食材抽屉"
              @click="drawerOpen = false"
            >
              <Icon name="close" :size="18" />
            </button>
          </div>
          <div class="theater-drawer-list">
            <button
              v-for="(item, idx) in ingredients"
              :key="idx"
              type="button"
              class="theater-ing-row"
              :class="{ done: checkedIngredients.includes(idx) }"
              :aria-pressed="checkedIngredients.includes(idx)"
              @click="emit('toggleIngredient', idx)"
            >
              <span class="theater-ing-check">
                <Icon
                  v-if="checkedIngredients.includes(idx)"
                  name="check"
                  :size="13"
                />
              </span>
              <span class="theater-ing-name">{{ item.name }}</span>
              <span class="theater-ing-amt rb-num">{{
                item.amount || "适量"
              }}</span>
            </button>
          </div>
        </aside>
      </div>

      <footer class="theater-foot">
        <div class="theater-foot-inner">
          <button
            type="button"
            class="theater-nav-btn secondary-nav"
            :disabled="step === 0"
            @click="goStep(step - 1)"
          >
            <Icon name="arrow" :size="18" />
            <span>上一步</span>
          </button>

          <button
            v-if="!isLast"
            type="button"
            class="theater-nav-btn primary-nav"
            @click="goStep(step + 1)"
          >
            <span>下一步</span>
            <Icon name="arrowRight" :size="18" />
          </button>

          <button
            v-else
            type="button"
            class="theater-nav-btn finish-nav"
            @click="emit('finish')"
          >
            <Icon name="check" :size="18" />
            <span>做好了，记一笔！</span>
          </button>
        </div>
      </footer>
    </div>
  </dialog>
</template>
