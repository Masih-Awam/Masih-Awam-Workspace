import { useMemo, useState } from "react";
import { ArrowDown, ArrowUp, Check, Copy, Download, Search, X } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import {
  exportRowsToCsv,
  exportRowsToJson,
  type QueryExecutionResult,
  type SqlColumn,
} from "@/domain/sql-query";

function downloadTextFile(filename: string, mime: string, content: string) {
  const blob = new Blob([content], { type: mime });
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = filename;
  a.click();
  URL.revokeObjectURL(url);
}

interface SortState {
  columnIndex: number;
  dir: "asc" | "desc";
}

interface SelectedCell {
  rowIndex: number;
  colIndex: number;
  column: SqlColumn;
  value: string | null;
  row: readonly (string | null)[];
}

export function SqlResultGrid({ result, queryName }: { result: QueryExecutionResult; queryName: string }) {
  const [filter, setFilter] = useState("");
  const [sort, setSort] = useState<SortState | null>(null);
  const [selectedCell, setSelectedCell] = useState<SelectedCell | null>(null);
  const [copiedKey, setCopiedKey] = useState<string | null>(null);

  const filteredAndSortedRows = useMemo(() => {
    const needle = filter.trim().toLowerCase();
    let list = result.rows;
    if (needle) {
      list = list.filter((row) =>
        row.some((cell) => cell !== null && cell.toLowerCase().includes(needle)),
      );
    }
    if (!sort) return list;
    const { columnIndex, dir } = sort;
    return [...list].sort((a, b) => {
      const av = a[columnIndex];
      const bv = b[columnIndex];
      if (av === null && bv === null) return 0;
      if (av === null) return 1;
      if (bv === null) return -1;
      const numA = Number(av);
      const numB = Number(bv);
      const cmp =
        av !== "" && bv !== "" && !Number.isNaN(numA) && !Number.isNaN(numB)
          ? numA - numB
          : av.localeCompare(bv);
      return dir === "asc" ? cmp : -cmp;
    });
  }, [result.rows, filter, sort]);

  const toggleSort = (columnIndex: number) => {
    setSort((prev) => {
      if (!prev || prev.columnIndex !== columnIndex) return { columnIndex, dir: "asc" };
      if (prev.dir === "asc") return { columnIndex, dir: "desc" };
      return null;
    });
  };

  const copyText = (key: string, text: string) => {
    void navigator.clipboard?.writeText(text);
    setCopiedKey(key);
    setTimeout(() => setCopiedKey((prev) => (prev === key ? null : prev)), 1500);
  };

  const baseFilename = queryName.trim().replace(/[^a-zA-Z0-9_-]+/g, "_") || "query_result";

  if (result.columns.length === 0) {
    return (
      <div className="flex h-full flex-col justify-between p-4 text-xs text-muted-foreground">
        <div className="space-y-1">
          <p className="font-medium text-foreground">{result.message}</p>
          {result.commandTag && <p className="font-mono">Command: {result.commandTag}</p>}
          {result.rowsAffected > 0 && <p>Rows affected: {result.rowsAffected}</p>}
        </div>
        <div className="border-t pt-2 text-[11px]">Duration: {result.durationMs} ms</div>
      </div>
    );
  }

  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="flex flex-wrap items-center gap-2 border-b bg-muted/20 px-3 py-1.5">
        <div className="relative w-52 max-w-full">
          <Search className="pointer-events-none absolute top-1/2 left-2 size-3.5 -translate-y-1/2 text-muted-foreground" />
          <Input
            value={filter}
            onChange={(e) => setFilter(e.target.value)}
            placeholder="Filter result rows..."
            aria-label="Filter result rows"
            className="h-7 pl-7 text-xs"
          />
        </div>
        <div className="ml-auto flex items-center gap-1.5">
          <Button
            type="button"
            variant="outline"
            size="xs"
            onClick={() =>
              downloadTextFile(
                `${baseFilename}.csv`,
                "text/csv;charset=utf-8",
                exportRowsToCsv(result.columns, filteredAndSortedRows),
              )
            }
          >
            <Download className="size-3.5" /> CSV
          </Button>
          <Button
            type="button"
            variant="outline"
            size="xs"
            onClick={() =>
              downloadTextFile(
                `${baseFilename}.json`,
                "application/json;charset=utf-8",
                exportRowsToJson(result.columns, filteredAndSortedRows),
              )
            }
          >
            <Download className="size-3.5" /> JSON
          </Button>
        </div>
      </div>

      <div className="min-h-0 flex-1 overflow-auto">
        <table className="w-full border-collapse text-left font-mono text-xs">
          <thead className="sticky top-0 z-10 bg-muted">
            <tr>
              <th className="w-10 border-r border-b px-2 py-1.5 text-center font-sans text-[11px] font-medium text-muted-foreground">
                #
              </th>
              {result.columns.map((col, idx) => {
                const activeSort = sort?.columnIndex === idx ? sort.dir : null;
                return (
                  <th key={`${col.name}-${idx}`} className="border-r border-b p-0 align-top">
                    <button
                      type="button"
                      onClick={() => toggleSort(idx)}
                      className="flex w-full items-center justify-between gap-2 px-2.5 py-1.5 text-left hover:bg-accent/70 focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-none"
                    >
                      <span className="min-w-0">
                        <span className="block truncate font-sans text-xs font-semibold text-foreground">
                          {col.name}
                        </span>
                        <span className="block truncate text-[10px] font-normal text-muted-foreground">
                          {col.type}
                        </span>
                      </span>
                      {activeSort === "asc" && <ArrowUp className="size-3 shrink-0 text-primary" />}
                      {activeSort === "desc" && <ArrowDown className="size-3 shrink-0 text-primary" />}
                    </button>
                  </th>
                );
              })}
            </tr>
          </thead>
          <tbody>
            {filteredAndSortedRows.length === 0 ? (
              <tr>
                <td colSpan={result.columns.length + 1} className="px-3 py-6 text-center font-sans text-xs text-muted-foreground">
                  No rows match the current view.
                </td>
              </tr>
            ) : (
              filteredAndSortedRows.map((row, rIdx) => (
                <tr key={rIdx} className="border-b hover:bg-accent/40">
                  <td className="border-r bg-muted/20 px-2 py-1 text-center text-[11px] text-muted-foreground">
                    {rIdx + 1}
                  </td>
                  {result.columns.map((col, cIdx) => {
                    const cell = row[cIdx] ?? null;
                    const isSelected = selectedCell?.rowIndex === rIdx && selectedCell?.colIndex === cIdx;
                    return (
                      <td
                        key={cIdx}
                        onClick={() => setSelectedCell({ rowIndex: rIdx, colIndex: cIdx, column: col, value: cell, row })}
                        className={`max-w-[320px] cursor-pointer truncate border-r px-2.5 py-1 ${
                          isSelected ? "bg-accent ring-1 ring-primary ring-inset" : ""
                        }`}
                      >
                        {cell === null ? (
                          <span className="italic text-muted-foreground">NULL</span>
                        ) : (
                          cell
                        )}
                      </td>
                    );
                  })}
                </tr>
              ))
            )}
          </tbody>
        </table>
      </div>

      {selectedCell && (
        <div className="flex flex-col gap-1.5 border-t bg-muted/30 px-3 py-2 text-xs">
          <div className="flex items-center justify-between gap-2">
            <span className="font-medium">
              Row {selectedCell.rowIndex + 1} · <span className="font-mono">{selectedCell.column.name}</span>{" "}
              <span className="font-mono text-[11px] text-muted-foreground">({selectedCell.column.type})</span>
            </span>
            <div className="flex items-center gap-1">
              <Button
                type="button"
                variant="ghost"
                size="xs"
                onClick={() => copyText("cell", selectedCell.value ?? "NULL")}
              >
                {copiedKey === "cell" ? <Check className="size-3 text-emerald-600" /> : <Copy className="size-3" />}
                Copy Cell
              </Button>
              <Button
                type="button"
                variant="ghost"
                size="xs"
                onClick={() =>
                  copyText("row", exportRowsToJson(result.columns, [selectedCell.row]))
                }
              >
                {copiedKey === "row" ? <Check className="size-3 text-emerald-600" /> : <Copy className="size-3" />}
                Copy Row
              </Button>
              <Button
                type="button"
                variant="ghost"
                size="icon-xs"
                aria-label="Close cell inspector"
                onClick={() => setSelectedCell(null)}
              >
                <X className="size-3.5" />
              </Button>
            </div>
          </div>
          <pre className="max-h-24 overflow-auto rounded border bg-background p-2 font-mono text-[11px] whitespace-pre-wrap">
            {selectedCell.value ?? "NULL"}
          </pre>
        </div>
      )}

      <div className="flex flex-wrap items-center gap-2 border-t bg-muted/20 px-3 py-1.5 text-[11px] text-muted-foreground">
        <span>
          {filteredAndSortedRows.length} row{filteredAndSortedRows.length === 1 ? "" : "s"}
          {filter.trim() ? ` (filtered from ${result.rows.length})` : ""}
        </span>
        {result.truncated && (
          <Badge variant="outline" className="border-amber-500/50 text-amber-600 dark:text-amber-400">
            Truncated
          </Badge>
        )}
        <span className="ml-auto font-mono">
          {result.durationMs} ms{result.commandTag ? ` · ${result.commandTag}` : ""}
        </span>
      </div>
    </div>
  );
}
