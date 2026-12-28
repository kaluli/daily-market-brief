import type { Metadata, Viewport } from "next";
import FundsHistoryView from "./FundsHistoryView";

export const metadata: Metadata = { title: "Fondos mes a mes · Daily Market Brief" };

export const viewport: Viewport = {
  width: "device-width",
  initialScale: 1,
  maximumScale: 1,
  userScalable: false,
};

export default function FondosPage() {
  return <FundsHistoryView />;
}
