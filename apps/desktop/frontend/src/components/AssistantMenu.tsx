import { useEffect, useId, useRef, useState, type KeyboardEvent } from "react";
import {
  assistantConnectionChangedEvent,
  chooseAssistantModel,
  listAssistantModels,
  openAssistantPage,
  type AssistantModel,
  type AssistantStatus,
} from "../data/assistant";
import { automaticLevel, levelName, reasoningOptions } from "../data/assistantReasoning";
import { useLoaded } from "../state/useLoaded";
import { Icon } from "./Icon";

/**
 * What the answers come from, on one button in the message box: how hard the
 * model thinks, what testing found of the choices, and the ChatGPT plan that
 * pays, with its usage page (as OpenAI's own example has it).
 */
export function AssistantMenu({
  status,
  busy,
  onHelp,
}: {
  status: AssistantStatus;
  /** An answer is on its way, and is given at the level it was asked at. */
  busy: boolean;
  onHelp: () => void;
}) {
  const [open, setOpen] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const menu = useRef<HTMLDivElement>(null);
  const button = useRef<HTMLButtonElement>(null);
  const id = useId();
  const { data: models } = useLoaded<AssistantModel[] | null>(() => listAssistantModels(), {
    events: [assistantConnectionChangedEvent],
    fallback: () => null,
  });
  const model = models?.find((item) => item.slug === status.model);
  const level = status.reasoning ?? "";
  const levels = model?.reasoning.length ? reasoningOptions(model.reasoning, level) : [];

  const close = () => {
    setOpen(false);
    button.current?.focus();
  };
  useEffect(() => {
    if (!open) return;
    const items = menu.current?.querySelectorAll<HTMLElement>("[role^=menuitem]");
    ([...(items ?? [])].find((item) => item.ariaChecked === "true") ?? items?.[0])?.focus();
    const onPointer = (event: PointerEvent) => {
      if (event.target instanceof Node && !menu.current?.parentElement?.contains(event.target)) {
        setOpen(false);
      }
    };
    document.addEventListener("pointerdown", onPointer);
    return () => document.removeEventListener("pointerdown", onPointer);
  }, [open]);

  const onKey = (event: KeyboardEvent) => {
    if (event.key === "Tab") return setOpen(false);
    if (event.key === "Escape") {
      event.stopPropagation();
      return close();
    }
    const items = [...(menu.current?.querySelectorAll<HTMLElement>("[role^=menuitem]") ?? [])];
    const at = items.indexOf(document.activeElement as HTMLElement);
    const next = {
      ArrowDown: (at + 1) % items.length,
      ArrowUp: (at - 1 + items.length) % items.length,
      Home: 0,
      End: items.length - 1,
    }[event.key];
    if (next === undefined) return;
    event.preventDefault();
    items[next]?.focus();
  };

  const choose = (value: string) => {
    close();
    if (!model || value === level) return;
    setSaving(true);
    setError("");
    chooseAssistantModel(model.slug, value)
      .catch(() => setError("The level could not be changed."))
      .finally(() => setSaving(false));
  };

  const chosen = level ? levelName(level) : "Automatic";
  return (
    <div className="assistant-menu">
      <button
        className="assistant-menu-button"
        type="button"
        ref={button}
        aria-haspopup="menu"
        aria-expanded={open}
        aria-controls={open ? id : undefined}
        aria-label={levels.length > 0 ? `Reasoning: ${chosen}` : undefined}
        onClick={() => setOpen(!open)}
      >
        {levels.length > 0 ? chosen : "ChatGPT plan"}
        <Icon name="chevron" />
      </button>
      {error && <span role="alert">{error}</span>}
      {open && (
        <div
          className="assistant-menu-list"
          id={id}
          ref={menu}
          role="menu"
          aria-label="Reasoning and your ChatGPT plan"
          onKeyDown={onKey}
        >
          {levels.length > 0 && (
            <div role="group" aria-label="Reasoning">
              <p aria-hidden="true">
                <span>Reasoning</span>
                <small>{model?.displayName}</small>
              </p>
              {levels.map((option) => (
                <button
                  type="button"
                  role="menuitemradio"
                  tabIndex={-1}
                  aria-checked={option.value === level}
                  disabled={busy || saving}
                  onClick={() => choose(option.value)}
                  key={option.value}
                >
                  <Icon name="check" />
                  <span>{option.value ? option.label : "Automatic"}</span>{" "}
                  {!option.value && <small>{levelName(automaticLevel)}</small>}
                </button>
              ))}
            </div>
          )}
          <button
            type="button"
            role="menuitem"
            tabIndex={-1}
            onClick={() => {
              setOpen(false);
              onHelp();
            }}
          >
            <span>Help choosing</span>
          </button>
          <button
            className="assistant-menu-plan"
            type="button"
            role="menuitem"
            tabIndex={-1}
            onClick={() => {
              close();
              void openAssistantPage("usage");
            }}
          >
            <span>Using ChatGPT plan</span> <strong>Manage usage</strong>
          </button>
        </div>
      )}
    </div>
  );
}
