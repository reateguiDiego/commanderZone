export interface TooltipViewport {
  readonly width: number;
  readonly height: number;
}

export interface TooltipLayout {
  readonly columns: number;
  readonly columnWidth: number;
  readonly width: number;
}

const EDGE = 12;
const PADDING_AND_BORDER = 26;
const COLUMN_GAP = 16;
const PREFERRED_COLUMN_WIDTH = 240;
const HEADER_SPACE = 60;

export function analysisTooltipLayout(viewport: TooltipViewport, bodyHeight: number, pinned = false): TooltipLayout {
  if (pinned && viewport.width <= 720) {
    const width = Math.max(1, Math.min(420, viewport.width - EDGE * 2));
    return { columns: 1, columnWidth: Math.max(1, width - PADDING_AND_BORDER), width };
  }
  const columnWidth = Math.max(1, Math.min(PREFERRED_COLUMN_WIDTH, viewport.width - EDGE * 2 - PADDING_AND_BORDER));
  const maxColumns = Math.max(1, Math.floor(
    (viewport.width - EDGE * 2 - PADDING_AND_BORDER + COLUMN_GAP) / (columnWidth + COLUMN_GAP),
  ));
  const availableHeight = Math.max(1, viewport.height - EDGE * 2 - HEADER_SPACE);
  const columns = Math.min(maxColumns, Math.max(1, Math.ceil(bodyHeight / availableHeight)));
  return {
    columns,
    columnWidth,
    width: columns * columnWidth + (columns - 1) * COLUMN_GAP + PADDING_AND_BORDER,
  };
}

export function analysisTooltipPosition(
  viewport: TooltipViewport,
  pointer: { readonly x: number; readonly y: number },
  size: { readonly width: number; readonly height: number },
): { left: number; top: number } {
  const offset = 16;
  const clamp = (value: number, max: number) => Math.max(EDGE, Math.min(value, Math.max(EDGE, max - EDGE)));
  const right = pointer.x + offset;
  const below = pointer.y + offset;
  const left = right + size.width <= viewport.width - EDGE ? right : pointer.x - offset - size.width;
  const above = pointer.y - offset - size.height;
  const spaceBelow = viewport.height - EDGE - below;
  const spaceAbove = pointer.y - offset - EDGE;
  const top = spaceBelow >= size.height || (spaceAbove < size.height && spaceBelow >= spaceAbove)
    ? below
    : above;
  return {
    left: clamp(left, viewport.width - size.width),
    top: clamp(top, viewport.height - size.height),
  };
}
