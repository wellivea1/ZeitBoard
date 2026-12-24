import type { QRCodeDrawing } from "../data/devices";

/**
 * A QR Code, dark on light in every theme: not every camera reads one that is
 * light on dark. Four units of paper around it are part of it.
 */
export function QRCode({ drawing, label }: { drawing: QRCodeDrawing; label: string }) {
  const side = drawing.size + 8;
  return (
    <svg
      className="qr-code"
      viewBox={`-4 -4 ${side} ${side}`}
      role="img"
      aria-label={label}
      shapeRendering="crispEdges"
    >
      <rect x="-4" y="-4" width={side} height={side} />
      <path d={drawing.path} />
    </svg>
  );
}
