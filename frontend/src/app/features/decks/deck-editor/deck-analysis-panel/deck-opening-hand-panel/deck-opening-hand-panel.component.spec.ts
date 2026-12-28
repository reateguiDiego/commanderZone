import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { vi } from 'vitest';
import { type Card, type CardFace } from '../../../../../core/models/card.model';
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
        { provide: DECK_ANALYSIS_STORE, useValue: { openingHand: hand, drawOpeningHand, hideCardPreview, displayCardName: (card: Card) => card.name } },
        { provide: DeviceProfileService, useValue: { hasHover } },
      ],
    }).overrideComponent(DeckOpeningHandPanelComponent, { set: { template: '' } }).compileComponents();
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.useRealTimers();
  });

  it('draws on the first click and shows the new hand after collecting the old one', () => {
    const component = TestBed.createComponent(DeckOpeningHandPanelComponent).componentInstance;
    component.drawNewHand();
    expect(component.animationPhase()).toBe('collecting');
    expect(drawOpeningHand).toHaveBeenCalledTimes(1);
    expect(component.visibleHand()[0].id).toBe('old');
    expect(hand()[0].id).toBe('new');

    component.onCardAnimationEnd(Object.assign(new Event('animationend'), { animationName: 'collect-hand-card' }) as AnimationEvent, 0);
    expect(drawOpeningHand).toHaveBeenCalledTimes(1);
    expect(component.animationPhase()).toBe('dealing');
    expect(component.visibleHand()[0].id).toBe('new');

    component.onCardAnimationEnd(Object.assign(new Event('animationend'), { animationName: 'deal-hand-card' }) as AnimationEvent, 0);
    expect(component.animationPhase()).toBe('idle');
  });

  it('accepts clicks during both collection and dealing', () => {
    const component = TestBed.createComponent(DeckOpeningHandPanelComponent).componentInstance;
    component.drawNewHand();
    component.drawNewHand();
    expect(drawOpeningHand).toHaveBeenCalledTimes(2);
    expect(component.animationPhase()).toBe('collecting');

    const collected = Object.assign(new Event('animationend'), { animationName: 'collect-hand-card' }) as AnimationEvent;
    component.onCardAnimationEnd(collected, 0);
    expect(component.animationPhase()).toBe('dealing');

    component.drawNewHand();
    expect(drawOpeningHand).toHaveBeenCalledTimes(3);
    expect(component.animationPhase()).toBe('collecting');
    component.onCardAnimationEnd(collected, 0);
    expect(component.animationPhase()).toBe('dealing');
  });

  it('draws immediately when reduced motion is enabled', () => {
    vi.stubGlobal('matchMedia', vi.fn(() => ({ matches: true })));
    const component = TestBed.createComponent(DeckOpeningHandPanelComponent).componentInstance;
    component.drawNewHand();
    expect(drawOpeningHand).toHaveBeenCalledTimes(1);
    expect(component.animationPhase()).toBe('idle');
  });

  it('updates the visible face name independently for each card and resets it on a new hand', () => {
    const component = TestBed.createComponent(DeckOpeningHandPanelComponent).componentInstance;
    const face: CardFace = { name: 'Frente', manaCost: null, typeLine: null, oracleText: null, power: null, toughness: null, loyalty: null, colors: [], imageUris: { normal: 'front' } };
    const card: Card = {
      id: 'card', scryfallId: 'card', name: 'Frente // Dorso', manaCost: null, typeLine: null, oracleText: null,
      colors: [], colorIdentity: [], legalities: {}, imageUris: {}, layout: 'transform', commanderLegal: true,
      set: null, collectorNumber: null, cardFaces: [face, { ...face, name: 'Dorso', imageUris: { normal: 'back' } }],
    };
    component.setCardFace('first', true);
    expect(component.visibleCardName(card, 'first')).toBe('Dorso');
    expect(component.visibleCardName(card, 'second')).toBe('Frente');
    vi.stubGlobal('matchMedia', vi.fn(() => ({ matches: true })));
    component.drawNewHand();
    expect(component.visibleCardName(card, 'first')).toBe('Frente');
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
