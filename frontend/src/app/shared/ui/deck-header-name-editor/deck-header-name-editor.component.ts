import { ChangeDetectionStrategy, ChangeDetectorRef, Component, ElementRef, ViewChild, computed, inject, input, output, signal } from '@angular/core';
import { LucideAngularModule } from 'lucide-angular';
import { RuntimeTranslatePipe } from '../../../core/localization/runtime-translate.pipe';
import { TooltipComponent } from '../tooltip/tooltip.component';
import { TextFitDirective } from '../text-fit/text-fit.directive';

@Component({
  selector: 'app-deck-header-name-editor',
  imports: [LucideAngularModule, RuntimeTranslatePipe, TooltipComponent, TextFitDirective],
  templateUrl: './deck-header-name-editor.component.html',
  styleUrl: './deck-header-name-editor.component.scss',
  host: { '[class.is-editing]': 'editing()' },
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class DeckHeaderNameEditorComponent {
  readonly name = input.required<string>();
  readonly ariaLabel = input.required<string>();
  readonly tooltipKey = input.required<string>();
  readonly initialTooltipPreview = input(false);
  readonly maxLength = input(20);
  readonly saving = input(false);
  readonly saveName = output<string>();

  readonly editing = signal(false);
  readonly draft = signal('');
  readonly currentNameLength = computed(() => this.draft().trim().length);

  private readonly changeDetector = inject(ChangeDetectorRef);
  @ViewChild('nameInput') private nameInput?: ElementRef<HTMLInputElement>;

  beginEditing(): void {
    if (this.saving()) {
      return;
    }

    this.draft.set(this.name());
    this.editing.set(true);

    // Mobile browsers require focus within the original user gesture to open the keyboard.
    this.changeDetector.detectChanges();
    this.nameInput?.nativeElement.focus();
    this.nameInput?.nativeElement.select();
  }

  finishEditing(): void {
    const nextName = this.draft().trim();
    this.editing.set(false);
    if (nextName && nextName !== this.name()) {
      this.saveName.emit(nextName);
    }
  }

  cancelEditing(): void {
    this.editing.set(false);
    this.draft.set(this.name());
  }

  handleInput(event: Event): void {
    if (event.target instanceof HTMLInputElement) {
      this.draft.set(event.target.value);
    }
  }

  handleKeydown(event: KeyboardEvent): void {
    if (event.key === 'Escape') {
      event.preventDefault();
      this.cancelEditing();
      return;
    }

    if (event.key === 'Enter') {
      event.preventDefault();
      (event.currentTarget as HTMLInputElement).blur();
    }
  }
}
