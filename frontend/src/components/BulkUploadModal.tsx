import { useEffect, useRef, useState } from "react";
import { Download, FileSpreadsheet, X } from "lucide-react";
import { downloadTemplate, uploadBulk } from "../api/bulkUploadApi";
import type { BulkKind, BulkResult } from "../api/bulkUploadApi";

interface Props {
  kind: BulkKind;
  onClose: () => void;
  onUploaded: () => void; // refresh the table behind the popup
}

export default function BulkUploadModal({ kind, onClose, onUploaded }: Props) {
  const label = kind === "sales" ? "Sales" : "Purchase";
  const inputRef = useRef<HTMLInputElement>(null);

  const [file, setFile] = useState<File | null>(null);
  const [supplier, setSupplier] = useState("");
  const [result, setResult] = useState<BulkResult | null>(null);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && !busy && onClose();
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose, busy]);

  const pick = (f: File | null) => {
    setFile(f);
    setResult(null); // a new file must be checked again
    setErr(null);
  };

  const run = async (dryRun: boolean) => {
    if (!file) return;
    setBusy(true);
    setErr(null);
    try {
      const r = await uploadBulk(kind, file, { dryRun, supplier: supplier.trim() || undefined });
      setResult(r);
      if (!dryRun && r.error_count === 0) onUploaded();
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Upload failed");
    } finally {
      setBusy(false);
    }
  };

  const template = async () => {
    try {
      await downloadTemplate(kind);
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Could not download the template");
    }
  };

  const done = result != null && !result.dry_run && result.error_count === 0;
  const checkedOk = result != null && result.dry_run && result.error_count === 0;
  const hasErrors = result != null && result.error_count > 0;

  return (
    <div className="fixed inset-0 z-50 flex items-start justify-center overflow-y-auto bg-black/40 p-4">
      <div className="w-full max-w-2xl bg-white rounded-xl shadow-xl my-10">
        <div className="flex items-center gap-3 px-6 py-4 border-b border-gray-200">
          <h2 className="text-lg font-semibold">Upload {label.toLowerCase()} data</h2>
          <button
            onClick={onClose}
            disabled={busy}
            className="ml-auto text-gray-400 hover:text-gray-700"
            title="Close"
          >
            <X size={18} />
          </button>
        </div>

        <div className="p-6 space-y-4">
          <div className="flex flex-wrap items-center gap-3">
            <button
              onClick={template}
              className="flex items-center gap-1.5 text-sm border border-gray-300 rounded-lg px-3 py-1.5 hover:bg-gray-50"
            >
              <Download size={14} /> Download template
            </button>
            <p className="text-xs text-gray-500">
              .xlsx or .csv, up to 5,000 rows. Only the first sheet is read.
            </p>
          </div>

          <div
            onClick={() => inputRef.current?.click()}
            className="flex items-center gap-3 border border-dashed border-gray-300 rounded-xl px-4 py-5 cursor-pointer hover:bg-gray-50"
          >
            <FileSpreadsheet size={20} className="text-gray-400" />
            <p className="text-sm text-gray-700">
              {file ? file.name : "Choose a file to upload"}
            </p>
            <input
              ref={inputRef}
              type="file"
              accept=".xlsx,.xlsm,.csv"
              className="hidden"
              onChange={(e) => pick(e.target.files?.[0] ?? null)}
            />
          </div>

          <div>
            <label className="text-[11px] text-gray-400 block mb-0.5">
              Supplier (only needed if the file has no Supplier Name column)
            </label>
            <input
              value={supplier}
              onChange={(e) => {
                setSupplier(e.target.value);
                setResult(null);
              }}
              className="w-full text-sm border border-gray-300 rounded-lg px-2.5 py-1.5"
            />
          </div>

          {err && <p className="text-sm text-red-600">{err}</p>}

          {/* ---- result ---- */}
          {result && (
            <div className="space-y-3">
              {done && (
                <p className="text-sm text-emerald-800 bg-emerald-50 border border-emerald-200 rounded-lg px-3 py-2">
                  Uploaded {result.inserted} {result.inserted === 1 ? "row" : "rows"}.
                </p>
              )}
              {checkedOk && (
                <p className="text-sm text-emerald-800 bg-emerald-50 border border-emerald-200 rounded-lg px-3 py-2">
                  All {result.valid_rows} rows are valid. Nothing is saved yet. Click Upload to save them.
                </p>
              )}
              {hasErrors && (
                <p className="text-sm text-red-800 bg-red-50 border border-red-200 rounded-lg px-3 py-2">
                  {result.error_count} {result.error_count === 1 ? "problem" : "problems"} found. Nothing was
                  saved. Fix the file and check it again.
                </p>
              )}

              {result.ignored_columns && result.ignored_columns.length > 0 && (
                <p className="text-xs text-amber-800 bg-amber-50 border border-amber-200 rounded-lg px-3 py-2">
                  These columns were not recognised and will be ignored: {result.ignored_columns.join(", ")}
                </p>
              )}

              {hasErrors && result.errors && (
                <div className="border border-gray-200 rounded-lg overflow-hidden">
                  <div className="max-h-64 overflow-y-auto">
                    <table className="w-full text-sm">
                      <thead className="bg-gray-50 text-left text-xs text-gray-500 sticky top-0">
                        <tr>
                          <th className="px-3 py-2 w-20">Row</th>
                          <th className="px-3 py-2">Problem</th>
                        </tr>
                      </thead>
                      <tbody>
                        {result.errors.map((e, i) => (
                          <tr key={i} className="border-t border-gray-100">
                            <td className="px-3 py-1.5 text-gray-600">{e.row === 0 ? "File" : e.row}</td>
                            <td className="px-3 py-1.5">{e.message}</td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                  {result.error_count > result.errors.length && (
                    <p className="text-xs text-gray-500 px-3 py-2 border-t border-gray-100">
                      Showing the first {result.errors.length} of {result.error_count} problems.
                    </p>
                  )}
                </div>
              )}
            </div>
          )}
        </div>

        <div className="flex justify-end gap-2 px-6 py-4 border-t border-gray-200">
          <button
            onClick={onClose}
            disabled={busy}
            className="text-sm border border-gray-300 rounded-lg px-4 py-1.5 hover:bg-gray-50"
          >
            {done ? "Close" : "Cancel"}
          </button>
          {!done && (
            <>
              <button
                onClick={() => run(true)}
                disabled={!file || busy}
                className="text-sm border border-gray-300 rounded-lg px-4 py-1.5 hover:bg-gray-50 disabled:opacity-40"
              >
                {busy && !checkedOk ? "Checking…" : "Check file"}
              </button>
              <button
                onClick={() => run(false)}
                disabled={!checkedOk || busy}
                className="text-sm bg-black text-white rounded-lg px-4 py-1.5 disabled:opacity-40"
              >
                {busy && checkedOk ? "Uploading…" : "Upload"}
              </button>
            </>
          )}
        </div>
      </div>
    </div>
  );
}