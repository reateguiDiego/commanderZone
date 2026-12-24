import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { vi } from 'vitest';
import { DeviceProfileService } from '../../../../../shared/services/device-profile.service';
import { DECK_ANALYSIS_STORE } from '../deck-analysis-store.token';
import { DeckOpeningHandPanelComponent } from './deck-opening-hand-panel.component';

describe('DeckOpeningHandPanelComponent', () => {
  const hand = signal([{ id: 'old' }]);
  const drawOpeningHand = vi.fn(() => hand.set([{ id: 'new' }]));
  const hideCardPreview = vi.fn();
  const hasHover = signal(true);

  beforeEach(async () => {
    hand.set([{ id: 'old' }]);
    drawOpeningHand.mockClear();
    hideCardPreview.mockClear();
    hasHover.set(true);
    vi.stubGlobal('matchMedia', vi.fn(() => ({ matches: false })));
    await TestBed.configureTestingModule({
      imports: [DeckOpeningHandPanelComponent],
      providers: [
        { provide: DECK_ANALYSIS_STORE, useValue: { openingHand: hand, drawOpeningHand, hideCardPreview } },
        { provide: DeviceProfileService, useValue: { hasHover } },
      ],
    }).overrideComponent(DeckOpeningHandPanelComponent, { set: { template: '' } }).compileComponents();
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.useRealTimers();
  });

  it('collects the old hand before drawing and ignores repeated clicks during the deal', () => {
    const component = TestBed.createComponent(DeckOpeningHandPanelComponent).componentInstance;
    component.drawNewHand();
    component.drawNewHand();
    expect(component.animationPhase()).toBe('collecting');
    expect(drawOpeningHand).not.toHaveBeenCalled();

    component.onCardAnimationEnd(Object.assign(new Event('animationend'), { animationName: 'collect-hand-card' }) as AnimationEvent, 0);
    expect(drawOpeningHand).toHaveBeenCalledTimes(1);
    expect(component.animationPhase()).toBe('dealing');

    component.onCardAnimationEnd(Object.assign(new Event('animationend'), { animationName: 'deal-hand-card' }) as AnimationEvent, 0);
    expect(component.animationPhase()).toBe('idle');
  });

  it('draws immediately when reduced motion is enabled', () => {
    vi.stubGlobal('matchMedia', vi.fn(() => ({ matches: true })));
    const component = TestBed.createComponent(DeckOpeningHandPanelComponent).componentInstance;
    component.drawNewHand();
    expect(drawOpeningHand).toHaveBeenCalledTimes(1);
    expect(component.animationPhase()).toBe('idle');
  });

  it('debounces hover and cancels a pending expansion when leaving', () => {
    vi.useFakeTimers();
    const component = TestBed.createComponent(DeckOpeningHandPanelComponent).componentInstance;
    const row = document.createElement('div');
    const card = document.createElement('button');
    card.className = 'opening-hand-card';
    card.dataset['cardId'] = 'first';
    row.append(card);
    const mouse = { pointerType: 'mouse', currentTarget: row, clientX: 0 } as unknown as PointerEvent;
    component.hoverRow(mouse, row);
    vi.advanceTimersByTime(99);
    expect(component.activeCardId()).toBeNull();
    component.leaveRow(mouse);
    vi.advanceTimersByTime(100);
    expect(component.activeCardId()).toBeNull();
    component.hoverRow(mouse, row);
    vi.advanceTimersByTime(100);
    expect(component.activeCardId()).toBe('first');
    component.leaveRow(mouse);
    vi.advanceTimersByTime(100);
    expect(component.activeCardId()).toBeNull();
  });

  it('toggles the expanded card on touch and switches between cards', () => {
    hasHover.set(false);
    const component = TestBed.createComponent(DeckOpeningHandPanelComponent).componentInstance;
    const tap = { detail: 1, pointerType: 'touch' } as PointerEvent;
    component.clickCard(tap, 'first');
    expect(component.activeCardId()).toBe('first');
    component.clickCard(tap, 'second');
    expect(component.activeCardId()).toBe('second');
    component.clickCard(tap, 'second');
    expect(component.activeCardId()).toBeNull();
  });
});
