import { importProvidersFrom } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { LucideAngularModule, Pencil } from 'lucide-angular';
import { DeckHeaderNameEditorComponent } from './deck-header-name-editor.component';

describe('DeckHeaderNameEditorComponent', () => {
  it('focuses the name input synchronously when the title is tapped', async () => {
    await TestBed.configureTestingModule({
      imports: [DeckHeaderNameEditorComponent],
      providers: [importProvidersFrom(LucideAngularModule.pick({ Pencil }))],
    }).compileComponents();

    const fixture = TestBed.createComponent(DeckHeaderNameEditorComponent);
    fixture.componentRef.setInput('name', 'My deck');
    fixture.componentRef.setInput('ariaLabel', 'Rename deck');
    fixture.componentRef.setInput('tooltipKey', 'Rename deck');
    fixture.detectChanges();

    const button = fixture.nativeElement.querySelector('button') as HTMLButtonElement;
    button.click();

    const input = fixture.nativeElement.querySelector('input') as HTMLInputElement;
    expect(input.value).toBe('My deck');
    expect(document.activeElement).toBe(input);
  });
});
