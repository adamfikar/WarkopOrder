import { useEffect, useMemo, useRef, useState } from 'react';
import { Minus, Plus, X } from 'lucide-react';
import type { MenuItem, ModifierGroup, ModifierOption } from '@/shared/types/api';
import { formatRupiah } from '@/shared/utils/format';

interface ModifierSheetProps {
  menu: MenuItem | null;
  onClose: () => void;
  onConfirm: (menu: MenuItem, quantity: number, options: ModifierOption[], note: string) => void;
}

export function ModifierSheet({ menu, onClose, onConfirm }: ModifierSheetProps) {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const [quantity, setQuantity] = useState(1);
  const [note, setNote] = useState('');
  const [selectedByGroup, setSelectedByGroup] = useState<Record<string, string[]>>({});
  const [errorMsg, setErrorMsg] = useState('');

  useEffect(() => {
    const dialog = dialogRef.current;
    if (!dialog) return;

    if (menu) {
      // Pre-select first available option for required SINGLE groups for faster ordering
      const initial: Record<string, string[]> = {};
      for (const grp of menu.modifier_groups) {
        if (grp.is_required && grp.selection_type === 'SINGLE') {
          const firstAvail = grp.options.find((o) => o.is_available);
          if (firstAvail) {
            initial[grp.id] = [firstAvail.id];
          }
        } else {
          initial[grp.id] = [];
        }
      }
      setSelectedByGroup(initial);
      setQuantity(1);
      setNote('');
      setErrorMsg('');
      if (!dialog.open) {
        dialog.showModal();
      }
    } else if (dialog.open) {
      dialog.close();
    }
  }, [menu]);

  const selectedOptions = useMemo(() => {
    if (!menu) return [];
    const out: ModifierOption[] = [];
    for (const grp of menu.modifier_groups) {
      const ids = selectedByGroup[grp.id] ?? [];
      for (const opt of grp.options) {
        if (ids.includes(opt.id)) {
          out.push(opt);
        }
      }
    }
    return out;
  }, [menu, selectedByGroup]);

  const unitPrice = useMemo(() => {
    if (!menu) return 0;
    return menu.base_price + selectedOptions.reduce((sum, o) => sum + o.price_delta, 0);
  }, [menu, selectedOptions]);

  function toggleOption(group: ModifierGroup, opt: ModifierOption) {
    if (!opt.is_available) return;
    setErrorMsg('');
    setSelectedByGroup((prev) => {
      const current = prev[group.id] ?? [];
      if (group.selection_type === 'SINGLE') {
        return { ...prev, [group.id]: [opt.id] };
      }
      const exists = current.includes(opt.id);
      if (exists) {
        return { ...prev, [group.id]: current.filter((id) => id !== opt.id) };
      }
      if (current.length >= group.max_select) {
        setErrorMsg(`Maksimal ${group.max_select} pilihan untuk ${group.name}.`);
        return prev;
      }
      return { ...prev, [group.id]: [...current, opt.id] };
    });
  }

  function handleSubmit() {
    if (!menu) return;
    for (const grp of menu.modifier_groups) {
      const count = (selectedByGroup[grp.id] ?? []).length;
      if (grp.is_required && count < grp.min_select) {
        setErrorMsg(`Pilih minimal ${grp.min_select} opsi pada "${grp.name}".`);
        return;
      }
    }
    onConfirm(menu, quantity, selectedOptions, note);
    onClose();
  }

  return (
    <dialog
      ref={dialogRef}
      className="warkop-sheet"
      onCancel={(e) => {
        e.preventDefault();
        onClose();
      }}
      onClick={(e) => {
        if (e.target === dialogRef.current) onClose();
      }}
    >
      {menu && (
        <div className="flex max-h-[88vh] flex-col rounded-t-2xl border border-[#E4D8C8] bg-[#FFFDF9] sm:rounded-2xl">
          {/* Header */}
          <div className="flex items-start justify-between gap-3 border-b border-[#E4D8C8] px-5 py-4">
            <div>
              <h2 className="text-lg font-bold tracking-tight text-[#2C1E16]">{menu.name}</h2>
              {menu.description && (
                <p className="mt-1 text-xs leading-relaxed text-[#756458]">{menu.description}</p>
              )}
              <p className="font-num mt-1.5 text-sm font-semibold text-[#5C3D2E]">
                {formatRupiah(menu.base_price)}
              </p>
            </div>
            <button
              type="button"
              onClick={onClose}
              aria-label="Tutup pilihan menu"
              className="flex h-9 w-9 shrink-0 items-center justify-center rounded-full border border-[#E4D8C8] bg-[#FAF7F2] text-[#5C3D2E] hover:bg-[#F1E8DC]"
            >
              <X className="h-4 w-4" />
            </button>
          </div>

          {/* Scrollable Modifier Groups */}
          <div className="flex-1 space-y-5 overflow-y-auto px-5 py-4">
            {menu.modifier_groups.map((grp) => {
              const selected = selectedByGroup[grp.id] ?? [];
              return (
                <fieldset key={grp.id} className="space-y-2.5">
                  <div className="flex items-baseline justify-between gap-2">
                    <legend className="text-sm font-bold text-[#2C1E16]">{grp.name}</legend>
                    <span className="text-[11px] font-medium text-[#756458]">
                      {grp.is_required ? 'Wajib' : 'Opsional'}
                      {grp.selection_type === 'MULTIPLE' ? ` • Maks ${grp.max_select}` : ' • Pilih 1'}
                    </span>
                  </div>

                  <div className="divide-y divide-[#EFE7DC] rounded-xl border border-[#E4D8C8] bg-[#FAF7F2]/60">
                    {grp.options.map((opt) => {
                      const isChecked = selected.includes(opt.id);
                      return (
                        <label
                          key={opt.id}
                          className={`flex min-h-[46px] cursor-pointer items-center justify-between gap-3 px-3.5 py-2.5 transition-colors ${
                            !opt.is_available ? 'cursor-not-allowed opacity-45' : 'hover:bg-[#F1E8DC]/60'
                          }`}
                        >
                          <div className="flex items-center gap-3">
                            <input
                              type={grp.selection_type === 'SINGLE' ? 'radio' : 'checkbox'}
                              name={`mod-${grp.id}`}
                              checked={isChecked}
                              disabled={!opt.is_available}
                              onChange={() => toggleOption(grp, opt)}
                              className="h-4 w-4 accent-[#B8502C]"
                            />
                            <span className="text-sm font-medium text-[#2C1E16]">
                              {opt.name}
                              {!opt.is_available && (
                                <span className="ml-1.5 text-xs text-[#B42318]">(Habis)</span>
                              )}
                            </span>
                          </div>
                          {opt.price_delta > 0 && (
                            <span className="font-num text-xs font-semibold text-[#5C3D2E]">
                              +{formatRupiah(opt.price_delta)}
                            </span>
                          )}
                        </label>
                      );
                    })}
                  </div>
                </fieldset>
              );
            })}

            {/* Item Note */}
            <div className="space-y-1.5">
              <label htmlFor="item-note" className="block text-sm font-bold text-[#2C1E16]">
                Catatan Dapur <span className="font-normal text-[#756458]">(opsional)</span>
              </label>
              <input
                id="item-note"
                type="text"
                maxLength={200}
                value={note}
                onChange={(e) => setNote(e.target.value)}
                placeholder="Contoh: telor matang, tanpa bawang goreng..."
                className="w-full rounded-xl border border-[#D8C9B6] bg-[#FFFDF9] px-3.5 py-2.5 text-sm text-[#2C1E16] placeholder:text-[#A39386] focus:border-[#5C3D2E] focus:outline-none"
              />
            </div>

            {errorMsg && (
              <p role="alert" className="rounded-lg border border-[#FCA5A5] bg-[#FEE2E2] px-3 py-2 text-xs font-medium text-[#991B1B]">
                {errorMsg}
              </p>
            )}
          </div>

          {/* Sticky Footer */}
          <div className="flex items-center gap-3 border-t border-[#E4D8C8] bg-[#FAF7F2] px-5 py-3.5">
            <div className="flex items-center rounded-xl border border-[#D8C9B6] bg-[#FFFDF9]">
              <button
                type="button"
                onClick={() => setQuantity((q) => Math.max(1, q - 1))}
                aria-label="Kurangi jumlah"
                className="flex h-11 w-10 items-center justify-center text-[#5C3D2E] hover:bg-[#F1E8DC]"
              >
                <Minus className="h-4 w-4" />
              </button>
              <span className="font-num w-8 text-center text-sm font-bold text-[#2C1E16]">
                {quantity}
              </span>
              <button
                type="button"
                onClick={() => setQuantity((q) => Math.min(50, q + 1))}
                aria-label="Tambah jumlah"
                className="flex h-11 w-10 items-center justify-center text-[#5C3D2E] hover:bg-[#F1E8DC]"
              >
                <Plus className="h-4 w-4" />
              </button>
            </div>

            <button
              type="button"
              onClick={handleSubmit}
              className="flex h-11 flex-1 items-center justify-between rounded-xl bg-[#B8502C] px-4 text-sm font-bold text-white transition-colors hover:bg-[#9A3F20] active:scale-[0.99]"
            >
              <span>Tambah</span>
              <span className="font-num">{formatRupiah(unitPrice * quantity)}</span>
            </button>
          </div>
        </div>
      )}
    </dialog>
  );
}
