"use client";

import { useEffect, useMemo, useState } from "react";
import { getFundsHistory, type Fund, type FundsHistory } from "@/lib/api";
import { chaseWinners, extreme, investableMonths, monthReturn, outcomes, type Currency } from "@/lib/funds";

const DEFAULT_AMOUNT = 5000;
/** Variación mensual a partir de la cual el color ya no se intensifica. */
const FULL_COLOR_AT = 0.15;

function pct(n: number, digits = 1): string {
  const v = (n * 100).toLocaleString("es-ES", { minimumFractionDigits: digits, maximumFractionDigits: digits });
  if (/^-?0(,0+)?$/.test(v)) return `${v.replace("-", "")} %`;
  return `${n > 0 ? "+" : ""}${v.replace("-", "−")} %`;
}

function money(n: number, c: Currency): string {
  return n.toLocaleString("es-ES", { style: "currency", currency: c, maximumFractionDigits: 0, useGrouping: "always" } as Intl.NumberFormatOptions);
}

function signedMoney(n: number, c: Currency): string {
  const r = Math.round(n);
  return `${r > 0 ? "+" : r < 0 ? "−" : ""}${money(Math.abs(r), c)}`;
}

function monthName(month: string, style: "short" | "long" = "long"): string {
  const [y, m] = month.split("-").map(Number);
  return new Date(Date.UTC(y, m - 1, 1)).toLocaleDateString("es-ES", { month: style, timeZone: "UTC" });
}

function dayName(day: string): string {
  return new Date(`${day}T00:00:00Z`).toLocaleDateString("es-ES", { day: "numeric", month: "long", year: "numeric", timeZone: "UTC" });
}

/** Azul si subió, rojo si bajó, más intenso cuanto mayor el cambio. El número siempre se ve. */
function tint(ret: number): React.CSSProperties {
  const strength = Math.min(Math.abs(ret) / FULL_COLOR_AT, 1) * 0.75;
  return { backgroundColor: ret >= 0 ? `rgba(37, 99, 235, ${strength})` : `rgba(220, 38, 38, ${strength})` };
}

/** Sin zoom en pantallas de móvil: ni pellizco ni doble toque. */
function useNoZoom() {
  useEffect(() => {
    if (!window.matchMedia("(max-width: 767px)").matches) return;
    let lastTouch = 0;
    const cancelPinch = (e: Event) => e.preventDefault();
    const onTouchMove = (e: TouchEvent) => {
      if (e.touches.length > 1) e.preventDefault();
    };
    const onTouchEnd = (e: TouchEvent) => {
      const interactive = (e.target as Element | null)?.closest?.("button, a, input, select, label");
      if (!interactive && e.timeStamp - lastTouch < 300) e.preventDefault();
      lastTouch = e.timeStamp;
    };
    document.addEventListener("gesturestart", cancelPinch, { passive: false });
    document.addEventListener("touchmove", onTouchMove, { passive: false });
    document.addEventListener("touchend", onTouchEnd, { passive: false });
    return () => {
      document.removeEventListener("gesturestart", cancelPinch);
      document.removeEventListener("touchmove", onTouchMove);
      document.removeEventListener("touchend", onTouchEnd);
    };
  }, []);
}

export default function FundsHistoryView() {
  useNoZoom();
  const [data, setData] = useState<FundsHistory | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [currency, setCurrency] = useState<Currency>("EUR");
  const [amountText, setAmountText] = useState(String(DEFAULT_AMOUNT));
  const [start, setStart] = useState<string | null>(null);

  useEffect(() => {
    getFundsHistory()
      .then(setData)
      .catch((e) => setError(e instanceof Error ? e.message : "No se pudo cargar"));
  }, []);

  const months = useMemo(() => investableMonths(data?.funds ?? []), [data]);

  if (error) return <p className="rounded-lg border border-red-500/40 bg-red-500/10 px-4 py-2 text-sm text-red-300">{error}</p>;
  if (!data) return <p className="py-12 text-center text-slate-400">Cargando…</p>;
  if (months.length === 0) {
    return (
      <div className="space-y-2">
        <h1 className="text-2xl font-bold">Fondos mes a mes</h1>
        <p className="text-slate-400">Todavía no hay precios guardados. Se cargan con <code>make funds</code>.</p>
      </div>
    );
  }

  const from = start ?? months[0];
  const amount = Math.max(0, Number(amountText) || 0);
  const lastDay = data.funds.map((f) => f.months[f.months.length - 1].day).sort().pop()!;

  return (
    <div className="space-y-10 max-md:[&_*]:[touch-action:pan-x_pan-y]">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold">Fondos mes a mes</h1>
          <p className="mt-1 text-sm text-slate-400">
            Cuánto subió o bajó cada fondo, con dividendos incluidos. Precios hasta el {dayName(lastDay)}.
          </p>
        </div>
        <div role="group" aria-label="Moneda" className="flex rounded border border-slate-600 text-sm">
          {(["EUR", "USD"] as const).map((c) => (
            <button
              key={c}
              onClick={() => setCurrency(c)}
              aria-pressed={currency === c}
              className={`px-3 py-2 ${currency === c ? "bg-slate-600 font-medium text-white" : "text-slate-300 hover:text-white"}`}
            >
              {c === "EUR" ? "En euros" : "En dólares"}
            </button>
          ))}
        </div>
      </div>

      <Calculator
        data={data}
        months={months}
        from={from}
        amount={amount}
        amountText={amountText}
        currency={currency}
        onAmount={setAmountText}
        onFrom={setStart}
      />
      <Strategies data={data} months={months.slice(months.indexOf(from))} from={from} amount={amount} currency={currency} />
      <MonthGrid funds={data.funds} months={months} currency={currency} lastDay={lastDay} />

      <p className="text-sm text-slate-400">
        Los resultados pasados no anticipan los futuros. No se descuentan comisiones ni impuestos.
        {currency === "EUR" && " En euros, el resultado también depende de cómo se movió el dólar."}
      </p>
    </div>
  );
}

type CalculatorProps = {
  data: FundsHistory;
  months: string[];
  from: string;
  amount: number;
  amountText: string;
  currency: Currency;
  onAmount: (v: string) => void;
  onFrom: (v: string) => void;
};

function Calculator({ data, months, from, amount, amountText, currency, onAmount, onFrom }: CalculatorProps) {
  const rows = outcomes(data.funds, from, amount, currency);
  const best = rows[0];
  const worst = rows[rows.length - 1];
  const max = Math.max(...rows.map((r) => Math.abs(r.ret)), 0.01);

  return (
    <section className="space-y-4">
      <h2 className="text-lg font-semibold">¿Y si hubieras invertido?</h2>
      <div className="flex flex-wrap items-end gap-3">
        <label className="flex flex-col gap-1 text-sm text-slate-400">
          Monto
          <input
            type="number"
            inputMode="decimal"
            min={0}
            value={amountText}
            onChange={(e) => onAmount(e.target.value)}
            className="w-32 rounded border border-slate-600 bg-slate-800 px-3 py-2 text-base text-white"
          />
        </label>
        <label className="flex flex-col gap-1 text-sm text-slate-400">
          Al empezar
          <select
            value={from}
            onChange={(e) => onFrom(e.target.value)}
            className="rounded border border-slate-600 bg-slate-800 px-3 py-2 text-base text-white"
          >
            {months.map((m) => (
              <option key={m} value={m}>
                {monthName(m)} {m.slice(0, 4)}
              </option>
            ))}
          </select>
        </label>
      </div>

      <p className="text-slate-200">
        Con {money(amount, currency)}, lo mejor habría sido <strong>{best.fund.name}</strong>: hoy tendrías{" "}
        <strong>{money(best.value, currency)}</strong>. Lo peor, <strong>{worst.fund.name}</strong>:{" "}
        <strong>{money(worst.value, currency)}</strong>.
      </p>

      <div>
        <div className="hidden grid-cols-[minmax(0,1.6fr)_minmax(0,1.4fr)_6rem_6rem_7rem] gap-4 border-b border-slate-700 pb-2 text-sm text-slate-400 md:grid">
          <span>Fondo</span>
          <span>Resultado</span>
          <span className="text-right">Tendrías</span>
          <span className="text-right">Diferencia</span>
          <span className="text-right">Peor momento</span>
        </div>
        <ul className="divide-y divide-slate-800">
          {rows.map(({ fund, value, ret, worst: low }) => (
            <li
              key={fund.ticker}
              className={`grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-4 gap-y-1 py-2.5 md:grid-cols-[minmax(0,1.6fr)_minmax(0,1.4fr)_6rem_6rem_7rem] ${
                fund.ticker === data.benchmark ? "-mx-2 rounded bg-slate-800 px-2" : ""
              }`}
            >
              <div className="min-w-0">
                <p className="text-slate-100">
                  {fund.name} <span className="text-sm text-slate-400">{fund.ticker}</span>
                </p>
                <p className="text-sm text-slate-400">{fund.description}</p>
              </div>
              <div className="order-last col-span-2 flex items-center gap-2 md:order-none md:col-span-1">
                <div className="relative h-2.5 flex-1" aria-hidden>
                  <span className="absolute inset-y-[-3px] left-1/2 w-px bg-slate-600" />
                  <span
                    className={`absolute inset-y-0 ${ret >= 0 ? "left-1/2 rounded-r bg-blue-500" : "right-1/2 rounded-l bg-red-500"}`}
                    style={{ width: `${(Math.abs(ret) / max) * 50}%` }}
                  />
                </div>
                <span className="w-20 text-right tabular-nums text-slate-100">{pct(ret)}</span>
              </div>
              <span className="text-right tabular-nums text-slate-100">{money(value, currency)}</span>
              <span className="hidden text-right tabular-nums text-slate-300 md:block">{signedMoney(value - amount, currency)}</span>
              <span className="hidden text-right tabular-nums text-slate-300 md:block">{pct(low)}</span>
              <span className="col-span-2 text-sm text-slate-400 md:hidden">
                {signedMoney(value - amount, currency)} · en su peor momento {pct(low)}
              </span>
            </li>
          ))}
        </ul>
      </div>
      <p className="text-sm text-slate-400">
        «Peor momento» es lo más que habrías llegado a perder sobre lo invertido, aunque después se recuperara.
      </p>
    </section>
  );
}

function Strategies({ data, months, from, amount, currency }: { data: FundsHistory; months: string[]; from: string; amount: number; currency: Currency }) {
  const rows = outcomes(data.funds, from, amount, currency);
  const benchmark = rows.find((r) => r.fund.ticker === data.benchmark);
  if (!benchmark) return null;
  const items = [
    { name: `${benchmark.fund.name} y no tocarlo`, note: "Lo que hace un inversor pasivo.", value: benchmark.value },
    {
      name: "Repartir por igual entre todos",
      note: `La misma parte en cada uno de los ${rows.length} fondos, sin elegir.`,
      value: rows.reduce((sum, r) => sum + r.value, 0) / rows.length,
    },
    {
      name: "Seguir al ganador",
      note: `Pasar todo, cada mes, al fondo que más subió el mes anterior.${
        from === investableMonths(data.funds)[0] ? ` En ${monthName(from)} queda en efectivo: no hay mes anterior guardado.` : ""
      }`,
      value: chaseWinners(data.funds, months, amount, currency),
    },
  ].sort((a, b) => b.value - a.value);

  return (
    <section className="space-y-4">
      <div>
        <h2 className="text-lg font-semibold">Tres formas de decidir sin adivinar</h2>
        <p className="mt-1 text-sm text-slate-400">
          Elegir el mejor fondo es fácil mirando hacia atrás. Estas reglas sí se podían seguir en {monthName(from)}.
        </p>
      </div>
      <ol className="divide-y divide-slate-800">
        {items.map((s) => (
          <li key={s.name} className="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-4 py-3">
            <div>
              <p className="text-slate-100">{s.name}</p>
              <p className="text-sm text-slate-400">{s.note}</p>
            </div>
            <div className="text-right tabular-nums">
              <p className="text-slate-100">{money(s.value, currency)}</p>
              <p className="text-sm text-slate-400">{amount > 0 ? pct(s.value / amount - 1) : "—"}</p>
            </div>
          </li>
        ))}
      </ol>
    </section>
  );
}

function MonthGrid({ funds, months, currency, lastDay }: { funds: Fund[]; months: string[]; currency: Currency; lastDay: string }) {
  const [picked, setPicked] = useState(months[months.length - 1]);
  const best = Object.fromEntries(months.map((m) => [m, extreme(funds, m, currency, "best")]));
  const worst = Object.fromEntries(months.map((m) => [m, extreme(funds, m, currency, "worst")]));
  const ranked = funds
    .map((fund) => ({ fund, ret: monthReturn(fund, picked, currency) }))
    .filter((r): r is { fund: Fund; ret: number } => r.ret !== null)
    .sort((a, b) => b.ret - a.ret);

  return (
    <section className="space-y-4">
      <div>
        <h2 className="text-lg font-semibold">Cómo le fue a cada uno, mes a mes</h2>
        <p className="mt-1 text-sm text-slate-400">
          Azul si subió, rojo si bajó. {monthName(lastDay.slice(0, 7)).replace(/^./, (c) => c.toUpperCase())} llega hasta el {dayName(lastDay)}.
        </p>
      </div>

      <table className="hidden w-full table-fixed border-separate border-spacing-0.5 text-sm md:table">
        <thead>
          <tr className="text-slate-400">
            <th scope="col" className="w-[9.5rem] py-1 text-left font-normal">Fondo</th>
            {months.map((m) => (
              <th key={m} scope="col" className="py-1 text-center font-normal">{monthName(m, "short")}</th>
            ))}
          </tr>
        </thead>
        <tbody>
          {funds.map((f) => (
            <tr key={f.ticker}>
              <th scope="row" className="truncate pr-2 text-left font-normal text-slate-200">{f.name}</th>
              {months.map((m) => {
                const ret = monthReturn(f, m, currency);
                if (ret === null) return <td key={m} className="text-center text-slate-500">—</td>;
                const isBest = best[m]?.fund.ticker === f.ticker;
                return (
                  <td
                    key={m}
                    title={`${f.name}, ${monthName(m)}: ${pct(ret, 2)}${isBest ? " (el mejor del mes)" : ""}`}
                    style={tint(ret)}
                    className={`rounded-sm py-1.5 text-center tabular-nums text-white ${isBest ? "font-bold outline outline-1 outline-white" : ""}`}
                  >
                    {pct(ret).replace(" %", "")}
                  </td>
                );
              })}
            </tr>
          ))}
        </tbody>
        <tfoot>
          {([["El mejor", best], ["El peor", worst]] as const).map(([label, picks]) => (
            <tr key={label} className="align-top text-slate-300">
              <th scope="row" className="pt-2 text-left font-normal text-slate-400">{label}</th>
              {months.map((m) => (
                <td key={m} className="pt-2 text-center">{picks[m]?.fund.ticker ?? "—"}</td>
              ))}
            </tr>
          ))}
        </tfoot>
      </table>
      <p className="hidden text-sm text-slate-400 md:block">Variación en %. El borde blanco marca el mejor de cada mes.</p>

      <div className="space-y-3 md:hidden">
        <label className="flex items-center gap-3 text-sm text-slate-400">
          Mes
          <select
            value={picked}
            onChange={(e) => setPicked(e.target.value)}
            className="flex-1 rounded border border-slate-600 bg-slate-800 px-3 py-2 text-base text-white"
          >
            {months.map((m) => (
              <option key={m} value={m}>
                {monthName(m)} {m.slice(0, 4)}
              </option>
            ))}
          </select>
        </label>
        <ul className="space-y-1">
          {ranked.map(({ fund, ret }) => (
            <li key={fund.ticker} style={tint(ret)} className="flex justify-between gap-3 rounded px-3 py-2">
              <span className="text-slate-100">{fund.name}</span>
              <span className="tabular-nums text-white">{pct(ret)}</span>
            </li>
          ))}
        </ul>
      </div>
    </section>
  );
}
