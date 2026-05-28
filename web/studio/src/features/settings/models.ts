export type ModelOption = {
  value: string;
  label: string;
  note?: string;
};

export type ModelGroup = {
  label: string;
  options: ModelOption[];
};

export const CUSTOM_MODEL_VALUE = "__custom__";

export const OPENROUTER_MODEL_GROUPS: ModelGroup[] = [
  {
    label: "Free",
    options: [
      {
        value: "deepseek/deepseek-v4-flash:free",
        label: "DeepSeek V4 Flash",
        note: "Free · text only",
      },
    ],
  },
  {
    label: "Fast",
    options: [
      {
        value: "anthropic/claude-3.5-haiku",
        label: "Claude 3.5 Haiku",
        note: "Fast · vision",
      },
      {
        value: "google/gemini-2.0-flash-001",
        label: "Gemini 2.0 Flash",
        note: "Fast · vision",
      },
      {
        value: "openai/gpt-4o-mini",
        label: "GPT-4o mini",
        note: "Fast · vision",
      },
      {
        value: "deepseek/deepseek-v4-flash",
        label: "DeepSeek V4 Flash",
        note: "Paid · text only",
      },
    ],
  },
  {
    label: "Balanced",
    options: [
      {
        value: "anthropic/claude-sonnet-4",
        label: "Claude Sonnet 4",
        note: "Recommended · vision",
      },
      {
        value: "anthropic/claude-3.5-sonnet",
        label: "Claude 3.5 Sonnet",
        note: "Vision",
      },
      {
        value: "openai/gpt-4o",
        label: "GPT-4o",
        note: "Vision",
      },
    ],
  },
  {
    label: "Premium",
    options: [
      {
        value: "anthropic/claude-opus-4",
        label: "Claude Opus 4",
        note: "Best quality · vision",
      },
      {
        value: "deepseek/deepseek-v4-pro",
        label: "DeepSeek V4 Pro",
        note: "Text only",
      },
    ],
  },
];

export const OPENROUTER_MODELS = OPENROUTER_MODEL_GROUPS.flatMap((group) => group.options);

export const ANTHROPIC_MODELS: ModelOption[] = [
  { value: "claude-sonnet-4-20250514", label: "Claude Sonnet 4" },
  { value: "claude-opus-4-20250514", label: "Claude Opus 4" },
  { value: "claude-3-5-sonnet-20241022", label: "Claude 3.5 Sonnet" },
  { value: "claude-3-5-haiku-20241022", label: "Claude 3.5 Haiku (fast)" },
];

export function isKnownOpenRouterModel(model: string): boolean {
  return OPENROUTER_MODELS.some((opt) => opt.value === model);
}

export function openRouterModelNote(model: string): string | undefined {
  return OPENROUTER_MODELS.find((opt) => opt.value === model)?.note;
}

export function isFreeOpenRouterModel(model: string): boolean {
  return model.endsWith(":free");
}
