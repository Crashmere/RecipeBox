import { today } from "./types";

export interface StepDuration {
  seconds: number;
  label: string;
}

/**
 * Parse natural-language Chinese cooking durations from a step instruction.
 * Supports patterns like: "半小时", "1小时30分", "1.5小时", "35分钟", "2~3分钟", "45秒".
 * Bounds: ignores < 10s or > 8h (28800s).
 */
export function parseStepDuration(text: string): StepDuration | null {
  if (!text) return null;

  // 1. "X小时Y分(钟)"
  const hourMinMatch = text.match(
    /(\d+(?:\.\d+)?)\s*(?:个)?小时\s*(?:(\d+)\s*分(?:钟)?)?/,
  );
  if (hourMinMatch) {
    const hours = parseFloat(hourMinMatch[1]);
    const mins = hourMinMatch[2] ? parseInt(hourMinMatch[2], 10) : 0;
    const totalSec = Math.round(hours * 3600 + mins * 60);
    if (totalSec >= 10 && totalSec <= 28800) {
      const totalMin = Math.round(totalSec / 60);
      return { seconds: totalSec, label: `计时 ${totalMin} 分钟` };
    }
  }

  // 2. "半小时"
  if (/半\s*(?:个)?小时/.test(text)) {
    return { seconds: 1800, label: "计时 30 分钟" };
  }

  // 3. Minutes (including ranges like "2~3分钟" or "2-3分" -> takes upper bound)
  const minMatch = text.match(
    /(\d+(?:\.\d+)?)(?:\s*[~～\-—到至]\s*(\d+(?:\.\d+)?))?\s*分钟?/,
  );
  if (minMatch) {
    const val = parseFloat(minMatch[2] || minMatch[1]);
    const totalSec = Math.round(val * 60);
    if (totalSec >= 10 && totalSec <= 28800) {
      const displayVal = Number.isInteger(val) ? String(val) : val.toFixed(1);
      return { seconds: totalSec, label: `计时 ${displayVal} 分钟` };
    }
  }

  // 4. Seconds (including ranges like "20~30秒")
  const secMatch = text.match(/(\d+)(?:\s*[~～\-—到至]\s*(\d+))?\s*秒(?:钟)?/);
  if (secMatch) {
    const val = parseInt(secMatch[2] || secMatch[1], 10);
    if (val >= 10 && val <= 28800) {
      return { seconds: val, label: `计时 ${val} 秒` };
    }
  }

  return null;
}

export function formatCountdown(totalSeconds: number): string {
  const sec = Math.max(0, Math.floor(totalSeconds));
  const h = Math.floor(sec / 3600);
  const m = Math.floor((sec % 3600) / 60);
  const s = sec % 60;
  if (h > 0) {
    return `${h}:${String(m).padStart(2, "0")}:${String(s).padStart(2, "0")}`;
  }
  return `${String(m).padStart(2, "0")}:${String(s).padStart(2, "0")}`;
}

export interface CookSessionState {
  date: string;
  checkedIngredients: number[];
  completedSteps: number[];
  activeStep: number;
}

function sessionKey(id: string): string {
  return "recipebox:cook:" + id;
}

export function loadCookSession(id: string): CookSessionState {
  const currentDay = today();
  const empty: CookSessionState = {
    date: currentDay,
    checkedIngredients: [],
    completedSteps: [],
    activeStep: 0,
  };
  if (!id) return empty;
  try {
    const raw = sessionStorage.getItem(sessionKey(id));
    if (!raw) return empty;
    const parsed = JSON.parse(raw) as Partial<CookSessionState>;
    if (parsed.date !== currentDay) {
      sessionStorage.removeItem(sessionKey(id));
      return empty;
    }
    return {
      date: currentDay,
      checkedIngredients: Array.isArray(parsed.checkedIngredients)
        ? parsed.checkedIngredients.filter(
            (n) => typeof n === "number" && Number.isInteger(n) && n >= 0,
          )
        : [],
      completedSteps: Array.isArray(parsed.completedSteps)
        ? parsed.completedSteps.filter(
            (n) => typeof n === "number" && Number.isInteger(n) && n >= 0,
          )
        : [],
      activeStep:
        typeof parsed.activeStep === "number" &&
        Number.isInteger(parsed.activeStep) &&
        parsed.activeStep >= 0
          ? parsed.activeStep
          : 0,
    };
  } catch {
    return empty;
  }
}

export function saveCookSession(id: string, data: CookSessionState): void {
  if (!id) return;
  try {
    sessionStorage.setItem(
      sessionKey(id),
      JSON.stringify({ ...data, date: today() }),
    );
  } catch {
    // Ignore storage quota / privacy mode errors
  }
}

export function clearCookSession(id: string): void {
  if (!id) return;
  try {
    sessionStorage.removeItem(sessionKey(id));
  } catch {}
}

/**
 * Gentle two-tone Web Audio chime when a cooking timer completes.
 */
export function playTimerChime(): void {
  try {
    const AudioCtx =
      window.AudioContext ||
      (window as unknown as { webkitAudioContext?: typeof AudioContext })
        .webkitAudioContext;
    if (!AudioCtx) return;
    const ctx = new AudioCtx();
    const now = ctx.currentTime;
    const notes = [587.33, 880]; // D5 -> A5
    notes.forEach((freq, i) => {
      const osc = ctx.createOscillator();
      const gain = ctx.createGain();
      osc.type = "sine";
      osc.frequency.setValueAtTime(freq, now + i * 0.22);
      gain.gain.setValueAtTime(0.001, now + i * 0.22);
      gain.gain.exponentialRampToValueAtTime(0.16, now + i * 0.22 + 0.03);
      gain.gain.exponentialRampToValueAtTime(0.001, now + i * 0.22 + 0.55);
      osc.connect(gain);
      gain.connect(ctx.destination);
      osc.start(now + i * 0.22);
      osc.stop(now + i * 0.22 + 0.6);
    });
    setTimeout(() => {
      ctx.close().catch(() => {});
    }, 1200);
  } catch {
    // Audio playback may be blocked or unsupported; fail silently
  }
}
