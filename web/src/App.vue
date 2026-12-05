<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useRoute } from "vue-router";
import Icon from "./components/Icon.vue";
import Modal from "./components/Modal.vue";
import { message, toastAction, clearToast, base } from "./api";
import { moreSheetOpen } from "./shell";

const route = useRoute();
const desktopMenuOpen = ref(false);
const isMobile = ref(false);

const hideHeader = computed(() =>
  Boolean(route.meta.workbench || route.meta.hideHeader),
);
const hideMobileNav = computed(() => Boolean(route.meta.hideMobileNav));
watch(
  hideMobileNav,
  (v) => {
    document.body.classList.toggle("rb-no-mobile-nav", v);
  },
  { immediate: true },
);
const isPantrySection = computed(() => route.path.startsWith("/pantry"));
const isRecipeSection = computed(
  () => !isPantrySection.value && route.path !== "/trash",
);
const smartCreateTo = computed(() =>
  isPantrySection.value ? "/pantry/new" : "/new",
);
const smartCreateLabel = computed(() =>
  isPantrySection.value ? "添加食品" : "记一道新菜",
);

let mq: MediaQueryList | null = null;
function syncViewport() {
  isMobile.value = mq ? mq.matches : window.innerWidth <= 760;
  if (isMobile.value) desktopMenuOpen.value = false;
  else moreSheetOpen.value = false;
}

onMounted(() => {
  mq = window.matchMedia("(max-width: 760px)");
  syncViewport();
  mq.addEventListener("change", syncViewport);
});

onBeforeUnmount(() => {
  mq?.removeEventListener("change", syncViewport);
  document.body.classList.remove("rb-no-mobile-nav");
});

watch(
  () => route.fullPath,
  () => {
    desktopMenuOpen.value = false;
    moreSheetOpen.value = false;
  },
);

function runToastAction() {
  const act = toastAction.value;
  clearToast();
  act?.onClick();
}
function toggleMore() {
  if (isMobile.value) {
    moreSheetOpen.value = !moreSheetOpen.value;
  } else {
    desktopMenuOpen.value = !desktopMenuOpen.value;
  }
}
</script>

<template>
  <a class="skip" href="#main">跳到内容</a>

  <header class="site-header" :class="{ 'workbench-hidden': hideHeader }">
    <div class="header-inner">
      <RouterLink to="/" class="brand">
        <img :src="base + 'recipebox.svg'" alt="" />
        <span>RecipeBox</span>
      </RouterLink>

      <nav class="desktop-nav" aria-label="主导航">
        <RouterLink to="/" :class="{ selected: isRecipeSection }">
          <Icon name="book" :size="17" />我的菜谱
        </RouterLink>
        <RouterLink to="/pantry" :class="{ selected: isPantrySection }">
          <Icon name="box" :size="17" />常备食品
        </RouterLink>
      </nav>

      <div class="header-end">
        <RouterLink
          v-if="route.path !== '/new' && route.path !== '/pantry/new'"
          :to="smartCreateTo"
          class="btn primary header-cta"
        >
          <Icon name="plus" :size="16" />{{ smartCreateLabel }}
        </RouterLink>

        <div
          class="menu-wrap"
          @focusout="
            (e) => {
              if (
                !(e.currentTarget as HTMLElement).contains(
                  e.relatedTarget as Node,
                )
              )
                desktopMenuOpen = false;
            }
          "
          @keydown.esc="desktopMenuOpen = false"
        >
          <button
            type="button"
            class="icon-btn"
            aria-label="更多功能"
            :aria-expanded="desktopMenuOpen || moreSheetOpen"
            @click="toggleMore"
          >
            <Icon name="menu" />
          </button>

          <div v-if="desktopMenuOpen" class="dropdown">
            <RouterLink to="/trash" @click="desktopMenuOpen = false">
              <Icon name="trash" :size="17" />回收站
            </RouterLink>
            <a :href="base + 'api/export'" @click="desktopMenuOpen = false">
              <Icon name="download" :size="17" />导出全部记录和照片
            </a>
          </div>
        </div>
      </div>
    </div>
  </header>

  <main id="main">
    <RouterView :key="route.path" />
  </main>

  <nav
    class="mobile-nav"
    :class="{ 'mobile-nav-hidden': hideMobileNav }"
    aria-label="手机导航"
  >
    <RouterLink
      to="/"
      class="mobile-nav-link"
      :class="{ selected: isRecipeSection }"
    >
      <Icon name="book" :size="20" />
      <span>我的菜谱</span>
    </RouterLink>

    <RouterLink
      :to="smartCreateTo"
      class="mobile-nav-fab"
      :aria-label="smartCreateLabel"
    >
      <Icon name="plus" :size="22" />
    </RouterLink>

    <RouterLink
      to="/pantry"
      class="mobile-nav-link"
      :class="{ selected: isPantrySection }"
    >
      <Icon name="box" :size="20" />
      <span>常备食品</span>
    </RouterLink>
  </nav>

  <Modal
    v-if="moreSheetOpen"
    title="更多功能"
    compact
    sheet
    @close="moreSheetOpen = false"
  >
    <div class="sheet-menu">
      <RouterLink to="/trash" @click="moreSheetOpen = false">
        <Icon name="trash" :size="18" />
        <span>回收站</span>
        <span class="sheet-menu-hint">30 天内可恢复</span>
      </RouterLink>
      <a :href="base + 'api/export'" @click="moreSheetOpen = false">
        <Icon name="download" :size="18" />
        <span>导出全部记录和照片</span>
        <span class="sheet-menu-hint">ZIP</span>
      </a>
    </div>
  </Modal>

  <Transition name="toast">
    <div v-if="message" class="toast" role="status">
      <Icon name="check" :size="16" />
      <span class="toast-text">{{ message }}</span>
      <button
        v-if="toastAction"
        type="button"
        class="toast-action"
        @click="runToastAction"
      >
        {{ toastAction.label }}
      </button>
    </div>
  </Transition>
</template>
