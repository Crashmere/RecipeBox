import { ref } from "vue";
import { api, notify } from "./api";
import type { OptionKey, OptionSet } from "./types";

export const optionsState = ref<OptionSet>({
  recipeCategories: [],
  pantryCategories: [],
  pantryLocations: [],
  pantryUnits: [],
  recipeTags: [],
  cookLogPrompts: [],
});

export const optionsLoaded = ref(false);
let inflight: Promise<OptionSet> | null = null;

export async function loadOptions(force = false): Promise<OptionSet> {
  if (optionsLoaded.value && !force) return optionsState.value;
  if (inflight && !force) return inflight;
  inflight = api<OptionSet>("options")
    .then((data) => {
      optionsState.value = data;
      optionsLoaded.value = true;
      return data;
    })
    .finally(() => {
      inflight = null;
    });
  return inflight;
}

export async function updateOptionKey(
  key: OptionKey,
  values: string[],
): Promise<OptionSet> {
  const clean = [
    ...new Set(values.map((s) => s.trim()).filter(Boolean)),
  ];
  const prev = [...optionsState.value[key]];
  optionsState.value = { ...optionsState.value, [key]: clean };
  try {
    const saved = await api<OptionSet>("options", {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ [key]: clean }),
    });
    optionsState.value = saved;
    optionsLoaded.value = true;
    return saved;
  } catch (err) {
    optionsState.value = { ...optionsState.value, [key]: prev };
    notify((err as Error).message);
    throw err;
  }
}

export async function addOptionItem(
  key: OptionKey,
  raw: string,
): Promise<boolean> {
  const val = raw.trim();
  if (!val) return false;
  const cur = optionsState.value[key];
  if (cur.includes(val)) return true;
  await updateOptionKey(key, [...cur, val]);
  return true;
}

export async function removeOptionItem(
  key: OptionKey,
  item: string,
): Promise<void> {
  const cur = optionsState.value[key];
  await updateOptionKey(
    key,
    cur.filter((x) => x !== item),
  );
}

export function syncOptionsFromRecord(e: {
  kind: "recipe" | "pantry";
  category?: string;
  location?: string;
  unit?: string;
  tags?: string[];
}) {
  if (!optionsLoaded.value) return;
  const next = { ...optionsState.value };
  const merge = (key: OptionKey, items: (string | undefined)[]) => {
    const cur = [...next[key]];
    let changed = false;
    for (const raw of items) {
      const v = (raw || "").trim();
      if (v && !cur.includes(v)) {
        cur.push(v);
        changed = true;
      }
    }
    if (changed) next[key] = cur;
  };
  if (e.kind === "recipe") {
    merge("recipeCategories", [e.category]);
    merge("recipeTags", e.tags || []);
  } else {
    merge("pantryCategories", [e.category]);
    merge("pantryLocations", [e.location]);
    merge("pantryUnits", [e.unit]);
  }
  optionsState.value = next;
}
