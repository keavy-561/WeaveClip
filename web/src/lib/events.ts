export const AI_PROMPT_EVENT = 'weaveclip:prompt-ai';

export function sendPromptToAi(text: string) {
  window.dispatchEvent(new CustomEvent<string>(AI_PROMPT_EVENT, { detail: text }));
}
