// Visuals for the canvas. Only the table visual exists today; bar, line,
// slicer and cross-filtering are tasks T-807 to T-810.

import { Cell, QueryResponse } from "./api.js";

export interface Visual {
  render(target: HTMLElement, data: QueryResponse): void;
}

function formatCell(c: Cell): string {
  if (c === null) return "(blank)";
  if (typeof c === "number") {
    return Number.isInteger(c) ? c.toLocaleString() : c.toLocaleString(undefined, { maximumFractionDigits: 4 });
  }
  return String(c);
}

export class TableVisual implements Visual {
  render(target: HTMLElement, data: QueryResponse): void {
    const table = document.createElement("table");
    const head = table.createTHead().insertRow();
    for (const col of data.columns) {
      const th = document.createElement("th");
      th.textContent = col;
      head.appendChild(th);
    }
    const body = table.createTBody();
    for (const row of data.rows) {
      const tr = body.insertRow();
      for (const cell of row) {
        const td = tr.insertCell();
        td.textContent = formatCell(cell);
        if (typeof cell === "number") td.className = "num";
      }
    }
    target.replaceChildren(table);
  }
}

export const pendingVisuals: Record<string, string> = {
  bar: "T-807",
  line: "T-808",
  slicer: "T-809",
  crossFilter: "T-810",
};
