import type { Fund } from "@/lib/api";

export type Currency = "EUR" | "USD";

const close = (f: Fund, i: number, c: Currency) => (c === "EUR" ? f.months[i].close_eur : f.months[i].close);
const low = (f: Fund, i: number, c: Currency) => (c === "EUR" ? f.months[i].low_eur : f.months[i].low);

/**
 * Meses en los que se puede invertir. El primero guardado (febrero) solo es
 * el punto de partida: el resultado de marzo se mide desde su último cierre.
 */
export function investableMonths(funds: Fund[]): string[] {
  const all = new Set(funds.flatMap((f) => f.months.slice(1).map((m) => m.month)));
  return Array.from(all).sort();
}

/** Rentabilidad de un mes (0.05 = +5 %), o null si faltan datos de ese mes o del anterior. */
export function monthReturn(f: Fund, month: string, c: Currency): number | null {
  const i = f.months.findIndex((m) => m.month === month);
  if (i < 1) return null;
  return close(f, i, c) / close(f, i - 1, c) - 1;
}

export type Outcome = {
  fund: Fund;
  value: number;
  ret: number;
  worst: number; // lo más que llegó a valer menos que lo invertido (0 si nunca perdió)
};

/** Qué habría pasado invirtiendo `amount` al empezar `month` y sin tocarlo, de mejor a peor. */
export function outcomes(funds: Fund[], month: string, amount: number, c: Currency): Outcome[] {
  return funds
    .flatMap((fund) => {
      const i = fund.months.findIndex((m) => m.month === month);
      if (i < 1) return [];
      const start = close(fund, i - 1, c);
      const ret = close(fund, fund.months.length - 1, c) / start - 1;
      let worst = 0;
      for (let k = i; k < fund.months.length; k++) worst = Math.min(worst, low(fund, k, c) / start - 1);
      return [{ fund, value: amount * (1 + ret), ret, worst }];
    })
    .sort((a, b) => b.ret - a.ret);
}

/** El fondo que más subió (o más bajó) en un mes. */
export function extreme(funds: Fund[], month: string, c: Currency, side: "best" | "worst"): { fund: Fund; ret: number } | null {
  let found: { fund: Fund; ret: number } | null = null;
  for (const fund of funds) {
    const ret = monthReturn(fund, month, c);
    if (ret === null) continue;
    if (!found || (side === "best" ? ret > found.ret : ret < found.ret)) found = { fund, ret };
  }
  return found;
}

/**
 * Cambiar cada mes al fondo que ganó el mes anterior: lo que tienta hacer al
 * mirar esta página. Empieza el segundo mes disponible, porque antes no hay
 * "mes anterior" que mirar; hasta entonces queda en efectivo.
 */
export function chaseWinners(funds: Fund[], months: string[], amount: number, c: Currency): number {
  let value = amount;
  const all = investableMonths(funds);
  for (const month of months) {
    const previous = all[all.indexOf(month) - 1];
    const winner = previous ? extreme(funds, previous, c, "best") : null;
    const ret = winner ? monthReturn(winner.fund, month, c) : null;
    if (ret !== null) value *= 1 + ret;
  }
  return value;
}
