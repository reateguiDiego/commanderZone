export class AnalysisHoverDismiss {
  private timeout: ReturnType<typeof setTimeout> | null = null;

  schedule(dismiss: () => void): void {
    this.cancel();
    this.timeout = setTimeout(() => {
      this.timeout = null;
      dismiss();
    }, 180);
  }

  cancel(): void {
    if (this.timeout !== null) {
      clearTimeout(this.timeout);
      this.timeout = null;
    }
  }
}
