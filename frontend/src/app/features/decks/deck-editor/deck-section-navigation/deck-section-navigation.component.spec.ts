import { importProvidersFrom } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { BarChart3, LucideAngularModule } from 'lucide-angular';
import { DeckSectionNavigationComponent } from './deck-section-navigation.component';

describe('DeckSectionNavigationComponent', () => {
  it('keeps the action mounted and inaccessible while switching tabs', async () => {
    await TestBed.configureTestingModule({
      imports: [DeckSectionNavigationComponent],
      providers: [provideRouter([]), importProvidersFrom(LucideAngularModule.pick({ BarChart3 }))],
    }).compileComponents();

    const fixture = TestBed.createComponent(DeckSectionNavigationComponent);
    fixture.detectChanges();
    const action = fixture.nativeElement.querySelector('.analysis-action') as HTMLElement;
    expect(action.hasAttribute('inert')).toBe(true);
    expect(action.querySelector('a')).toBeNull();

    fixture.componentRef.setInput('analysisLink', ['/decks', 'example', 'analysis']);
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('.analysis-action')).toBe(action);
    expect(action.classList.contains('analysis-action--visible')).toBe(true);
    expect(action.hasAttribute('inert')).toBe(false);
    const link = action.querySelector('a') as HTMLAnchorElement;
    expect(link.getAttribute('href')).toBe('/decks/example/analysis');

    fixture.componentRef.setInput('analysisLink', null);
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('.analysis-action')).toBe(action);
    expect(action.hasAttribute('inert')).toBe(true);
    expect(action.classList.contains('analysis-action--visible')).toBe(false);
    await fixture.whenRenderingDone();
    expect(action.querySelector('a')).toBeNull();
  });
});
