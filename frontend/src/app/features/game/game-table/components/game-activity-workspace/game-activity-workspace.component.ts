import {
  AfterViewInit,
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  OnDestroy,
  inject,
  input,
  output,
  signal,
} from '@angular/core';
import { TabListComponent, type TabListItem } from '../../../../../shared/ui/tab-list/tab-list.component';
import { RuntimeTranslatePipe } from '../../../../../core/localization/runtime-translate.pipe';

const DUAL_FEED_MIN_REM = 68;

@Component({
  selector: 'app-game-activity-workspace',
  imports: [TabListComponent, RuntimeTranslatePipe],
  templateUrl: './game-activity-workspace.component.html',
  styleUrl: './game-activity-workspace.component.scss',
  host: { '[class.dual-feeds]': 'dualFeeds()' },
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class GameActivityWorkspaceComponent implements AfterViewInit, OnDestroy {
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  private observer: ResizeObserver | null = null;

  readonly tabs = input.required<readonly TabListItem[]>();
  readonly activeTab = input.required<string>();
  readonly tabSelected = output<string>();
  readonly dualFeedsChanged = output<boolean>();
  readonly dualFeeds = signal(false);

  ngAfterViewInit(): void {
    this.observer = new ResizeObserver(() => this.updateLayout());
    this.observer.observe(this.host);
  }

  ngOnDestroy(): void {
    this.observer?.disconnect();
  }

  private updateLayout(): void {
    const root = this.host.ownerDocument.documentElement;
    const fontSize = Number.parseFloat(this.host.ownerDocument.defaultView?.getComputedStyle(root).fontSize ?? '16');
    const dual = this.host.getBoundingClientRect().width >= DUAL_FEED_MIN_REM * (fontSize || 16);
    if (dual === this.dualFeeds()) return;
    this.dualFeeds.set(dual);
    this.dualFeedsChanged.emit(dual);
  }
}
