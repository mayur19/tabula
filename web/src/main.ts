// Entry point of the thin report canvas: lists the model fields and runs
// one query at a time into a table visual.

import { ApiError, fetchModel, ModelInfo, runQuery } from "./api.js";
import { TableVisual } from "./visuals.js";

function el<T extends HTMLElement>(id: string): T {
  const node = document.getElementById(id);
  if (!node) throw new Error(`missing element #${id}`);
  return node as T;
}

function quoteTable(name: string): string {
  return /^[A-Za-z_][A-Za-z0-9_.]*$/.test(name) ? name : `'${name.replace(/'/g, "''")}'`;
}

function renderFields(model: ModelInfo, onPick: (text: string) => void): void {
  const aside = el<HTMLElement>("fields");
  aside.replaceChildren();
  const addList = (title: string, items: string[]) => {
    const h = document.createElement("h2");
    h.textContent = title;
    const ul = document.createElement("ul");
    for (const item of items) {
      const li = document.createElement("li");
      li.textContent = item;
      li.addEventListener("click", () => onPick(item));
      ul.appendChild(li);
    }
    aside.append(h, ul);
  };
  if (model.measures.length > 0) {
    addList("Measures", model.measures.map((m) => `[${m.name}]`));
  }
  for (const t of model.tables) {
    addList(`${t.name} (${t.rows.toLocaleString()} rows)`, t.columns.map((c) => `${quoteTable(t.name)}[${c.name}]`));
  }
}

async function main(): Promise<void> {
  const status = el<HTMLSpanElement>("status");
  const expr = el<HTMLTextAreaElement>("expr");
  const groupBy = el<HTMLInputElement>("group-by");
  const target = el<HTMLDivElement>("visual");
  const visual = new TableVisual();

  try {
    const model = await fetchModel();
    el<HTMLSpanElement>("model-name").textContent = `model: ${model.name}`;
    renderFields(model, (text) => {
      expr.setRangeText(text, expr.selectionStart, expr.selectionEnd, "end");
      expr.focus();
    });
  } catch (e) {
    status.textContent = `could not load model: ${(e as Error).message}`;
    status.className = "error";
  }

  el<HTMLFormElement>("query-form").addEventListener("submit", async (ev) => {
    ev.preventDefault();
    status.className = "muted";
    status.textContent = "running…";
    const cols = groupBy.value.split(",").map((s) => s.trim()).filter((s) => s.length > 0);
    try {
      const res = await runQuery({ evaluate: expr.value, groupBy: cols });
      visual.render(target, res);
      status.textContent = `${res.rows.length} row(s) in ${res.elapsedMs.toFixed(1)} ms`;
    } catch (e) {
      const msg = e instanceof ApiError ? `${e.code}: ${e.message}` : (e as Error).message;
      status.textContent = msg;
      status.className = "error";
      target.replaceChildren();
    }
  });
}

void main();
