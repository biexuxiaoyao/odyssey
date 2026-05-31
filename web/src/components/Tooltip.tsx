import { ReactNode } from 'react';

interface TooltipProps {
  children: ReactNode;
  text: string;
  side?: 'top' | 'bottom' | 'left' | 'right';
  wide?: boolean;
}

export function Tooltip({ children, text, side = 'top', wide }: TooltipProps) {
  return (
    <span className="tooltip-wrapper" data-tooltip-side={side}>
      {children}
      <span className={`tooltip-bubble${wide ? ' wide' : ''}`}>{text}</span>
    </span>
  );
}
