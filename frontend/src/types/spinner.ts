export type SpinnerSize = 'xs' | 'sm' | 'md' | 'lg' | 'xl' | number;

export interface LoadingSpinnerProps {
  /** Size preset ('xs' | 'sm' | 'md' | 'lg' | 'xl') or custom pixel number */
  size?: SpinnerSize;
  /** Optional loading text label displayed alongside the spinner */
  label?: string;
  /** Optional secondary subtitle or progress description */
  description?: string;
  /** Layout orientation of spinner and labels */
  layout?: 'horizontal' | 'vertical';
  /** Whether to render as an overlay covering parent container */
  overlay?: boolean;
  /** Whether to apply backdrop blur when in overlay mode */
  blur?: boolean;
}
