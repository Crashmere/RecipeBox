import { createApp } from "vue";
import { createRouter, createWebHistory } from "vue-router";
import App from "./App.vue";
import Library from "./pages/Library.vue";
import Editor from "./pages/Editor.vue";
import Detail from "./pages/Detail.vue";
import Pantry from "./pages/Pantry.vue";
import Trash from "./pages/Trash.vue";
import "./style.css";
import "./keyboard";
const router = createRouter({
  history: createWebHistory(import.meta.env.BASE_URL),
  routes: [
    { path: "/", component: Library, meta: { workbench: true } },
    { path: "/new", component: Editor, meta: { hideHeader: true, hideMobileNav: true } },
    { path: "/recipes/:id", component: Detail, meta: { hideHeader: true } },
    { path: "/edit/:id", component: Editor, meta: { hideHeader: true, hideMobileNav: true } },
    { path: "/pantry", component: Pantry, meta: { workbench: true } },
    { path: "/pantry/new", component: Editor, meta: { hideHeader: true, hideMobileNav: true } },
    { path: "/trash", component: Trash, meta: { workbench: true } },
    { path: "/:pathMatch(.*)*", redirect: "/" },
  ],
  scrollBehavior(to, from, saved) {
    return saved || { top: 0 };
  },
});
router.afterEach(() => {
  document.title = "RecipeBox";
});
createApp(App).use(router).mount("#app");
