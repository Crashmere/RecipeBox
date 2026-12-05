export interface CategoryCardStyle {
  bg: string;
  accent: string;
  kicker: string;
}

const CATEGORY_MAP: Record<string, CategoryCardStyle> = {
  家常菜: { bg: "#f5eee2", accent: "#9e5c3b", kicker: "家的味道" },
  荤菜: { bg: "#f8ece6", accent: "#b84631", kicker: "地道家常" },
  素菜: { bg: "#edf2e8", accent: "#567049", kicker: "清爽时蔬" },
  汤羹: { bg: "#eef2eb", accent: "#4e6d56", kicker: "暖胃好汤" },
  主食: { bg: "#f6efe0", accent: "#a36c2e", kicker: "一碗好主食" },
  早餐: { bg: "#f9f1de", accent: "#ab7727", kicker: "元气早安" },
  烘焙甜品: { bg: "#f7ecec", accent: "#a8565d", kicker: "甜蜜时刻" },
  凉菜: { bg: "#ebf3ee", accent: "#4a735b", kicker: "爽口小菜" },
  方便速食: { bg: "#f8ece6", accent: "#b84631", kicker: "速食" },
  米面粮油: { bg: "#f6efe0", accent: "#a36c2e", kicker: "粮油" },
  罐头干货: { bg: "#f3eee3", accent: "#8d6d4d", kicker: "干货" },
  零食饮品: { bg: "#f9f1de", accent: "#ab7727", kicker: "零食" },
  调味品: { bg: "#edf2e8", accent: "#567049", kicker: "调味" },
};

export function indexCardStyle(cat: string): CategoryCardStyle {
  return (
    CATEGORY_MAP[cat] || {
      bg: "#f3eee3",
      accent: "#8d6d4d",
      kicker: cat || "家庭菜谱",
    }
  );
}
