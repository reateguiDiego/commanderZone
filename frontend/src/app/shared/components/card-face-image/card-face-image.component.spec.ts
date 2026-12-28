import { importProvidersFrom, signal } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { gsap } from 'gsap';
import { LucideAngularModule, RotateCw } from 'lucide-angular';
import { Card, CardFace } from '../../../core/models/card.model';
import { DeviceProfileService } from '../../services/device-profile.service';
import { ImagePreloadQueueService } from '../../services/image-preload-queue.service';
import { CardFaceImageComponent } from './card-face-image.component';

describe('CardFaceImageComponent', () => {
  let isMobile: ReturnType<typeof signal<boolean>>;
  let isDesktopLayout: ReturnType<typeof signal<boolean>>;
  let hasCoarsePointer: ReturnType<typeof signal<boolean>>;
  let hasHover: ReturnType<typeof signal<boolean>>;

  afterEach(() => {
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
  });

  beforeEach(async () => {
    isMobile = signal(false);
    isDesktopLayout = signal(true);
    hasCoarsePointer = signal(false);
    hasHover = signal(true);
    vi.stubGlobal('Image', class {
      complete = true;
      naturalWidth = 1;
      onload: (() => void) | null = null;
      onerror: (() => void) | null = null;

      set src(_value: string) {
        this.onload?.();
      }
    });

    await TestBed.configureTestingModule({
      imports: [CardFaceImageComponent],
      providers: [
        importProvidersFrom(LucideAngularModule.pick({ RotateCw })),
        { provide: DeviceProfileService, useValue: { isMobile, isDesktopLayout, hasCoarsePointer, hasHover } },
        { provide: ImagePreloadQueueService, useValue: imagePreloadQueueStub() },
      ],
    }).compileComponents();
  });

  it('renders the primary card image without a toggle for single-faced cards', () => {
    const fixture = createComponent(cardFixture());
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelector('img')?.getAttribute('src')).toBe('/front.jpg');
    expect(fixture.nativeElement.querySelector('.card-face-image__toggle')).toBeNull();
  });

  it('can preserve the portrait scan for a landscape-reading face', () => {
    const fixture = createComponent(cardFixture({
      layout: 'battle',
      typeLine: 'Battle — Siege',
      cardFaces: [cardFace('Invasion', '/front.jpg', 'Battle — Siege')],
    }));
    fixture.detectChanges();
    expect((fixture.nativeElement as HTMLElement).classList.contains('card-face-image--landscape')).toBe(true);

    fixture.componentRef.setInput('landscapePresentation', 'scan');
    fixture.detectChanges();
    expect((fixture.nativeElement as HTMLElement).classList.contains('card-face-image--landscape')).toBe(false);
  });

  it('toggles to the alternate face image for double-faced cards', async () => {
    const fixture = createComponent(cardFixture({
      imageUris: {},
      cardFaces: [
        cardFace('Front', '/face-front.jpg'),
        cardFace('Back', '/face-back.jpg'),
      ],
    }));
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelector('img')?.getAttribute('src')).toBe('/face-front.jpg');

    mockGsapFlipAnimation();

    const toggle = fixture.nativeElement.querySelector('app-card-face-toggle-button button') as HTMLButtonElement;
    toggle.click();
    await Promise.resolve();
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelector('img')?.getAttribute('src')).toBe('/face-back.jpg');
  });

  it('updates the battle rotation class from the visible face after flipping', async () => {
    const fixture = createComponent(cardFixture({
      typeLine: 'Battle - Siege',
      imageUris: {},
      cardFaces: [
        cardFace('Invasion', '/face-front.jpg', 'Battle - Siege'),
        cardFace('Awakened Land', '/face-back.jpg', 'Land'),
      ],
    }));
    fixture.componentRef.setInput('battle', true);
    fixture.detectChanges();

    expect((fixture.nativeElement as HTMLElement).classList.contains('card-face-image--battle')).toBe(true);

    mockGsapFlipAnimation();
    const toggle = fixture.nativeElement.querySelector('app-card-face-toggle-button button') as HTMLButtonElement;
    toggle.click();
    await Promise.resolve();
    fixture.detectChanges();

    expect((fixture.nativeElement as HTMLElement).classList.contains('card-face-image--battle')).toBe(false);
  });

  it('keeps allowing repeated toggles after the first flip', async () => {
    const fixture = createComponent(cardFixture({
      imageUris: {},
      cardFaces: [
        cardFace('Front', '/face-front.jpg'),
        cardFace('Back', '/face-back.jpg'),
      ],
    }));
    fixture.detectChanges();

    mockGsapFlipAnimation();

    const toggle = fixture.nativeElement.querySelector('app-card-face-toggle-button button') as HTMLButtonElement;
    toggle.click();
    await Promise.resolve();
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('img')?.getAttribute('src')).toBe('/face-back.jpg');

    toggle.click();
    await Promise.resolve();
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('img')?.getAttribute('src')).toBe('/face-front.jpg');
  });

  it('uses the normal image when other variants are available', () => {
    const fixture = createComponent(cardFixture({
      imageUris: {
        normal: '/normal.jpg',
        large: '/large.jpg',
      },
    }));
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelector('img')?.getAttribute('src')).toBe('/normal.jpg');
  });

  it('uses the small image only when requested for a thumbnail', () => {
    const fixture = createComponent(cardFixture({
      imageUris: {
        small: '/small.jpg',
        normal: '/normal.jpg',
      },
    }));
    fixture.componentRef.setInput('imageResolution', 'small');
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelector('img')?.getAttribute('src')).toBe('/small.jpg');
  });

  it('preloads the normal alternate face after the visible face has loaded', () => {
    const requestedUrls: string[] = [];
    vi.stubGlobal('Image', class {
      complete = true;
      naturalWidth = 1;
      onload: (() => void) | null = null;
      onerror: (() => void) | null = null;
      decoding = 'auto';
      fetchPriority = 'auto';

      set src(value: string) {
        requestedUrls.push(value);
        this.onload?.();
      }
    });
    const fixture = createComponent(cardFixture({
      imageUris: {},
      cardFaces: [
        cardFace('Front', '/preload-front.jpg'),
        cardFace('Back', '/preload-back.jpg'),
      ],
    }));
    fixture.detectChanges();

    const image = fixture.nativeElement.querySelector('img') as HTMLImageElement;
    expect(requestedUrls).toEqual([]);

    image.dispatchEvent(new Event('load'));

    expect(requestedUrls).toEqual(['/preload-back.jpg']);
  });

  it('does not preload an alternate face for a small thumbnail', () => {
    const requestedUrls: string[] = [];
    vi.stubGlobal('Image', class {
      complete = true;
      naturalWidth = 1;
      onload: (() => void) | null = null;
      onerror: (() => void) | null = null;
      decoding = 'auto';
      fetchPriority = 'auto';

      set src(value: string) {
        requestedUrls.push(value);
        this.onload?.();
      }
    });
    const fixture = createComponent(cardFixture({
      imageUris: { small: '/preload-small-front.jpg' },
      cardFaces: [
        cardFace('Front', '/preload-small-front.jpg'),
        cardFace('Back', '/preload-small-back.jpg'),
      ],
    }));
    fixture.componentRef.setInput('imageResolution', 'small');
    fixture.detectChanges();

    const image = fixture.nativeElement.querySelector('img') as HTMLImageElement;
    image.dispatchEvent(new Event('load'));

    expect(requestedUrls).toEqual([]);
  });

  it('enables the 3D rendering class only while a card face is flipping', async () => {
    const fixture = createComponent(cardFixture({
      imageUris: {},
      cardFaces: [
        cardFace('Front', '/face-front.jpg'),
        cardFace('Back', '/face-back.jpg'),
      ],
    }));
    const completions: Array<() => void> = [];
    vi.spyOn(window, 'requestAnimationFrame').mockImplementation((callback: FrameRequestCallback) => {
      callback(0);
      return 1;
    });
    vi.spyOn(gsap, 'killTweensOf').mockImplementation(() => undefined);
    vi.spyOn(gsap, 'set').mockImplementation(() => undefined as never);
    vi.spyOn(gsap, 'to').mockImplementation((_target, vars) => {
      completions.push(() => vars.onComplete?.());
      return { kill: vi.fn() } as unknown as gsap.core.Tween;
    });
    fixture.detectChanges();

    const toggle = fixture.nativeElement.querySelector('app-card-face-toggle-button button') as HTMLButtonElement;
    toggle.click();
    await Promise.resolve();
    fixture.detectChanges();

    expect((fixture.nativeElement as HTMLElement).classList.contains('card-face-image--flipping')).toBe(true);

    completions[0]?.();
    fixture.detectChanges();
    expect((fixture.nativeElement as HTMLElement).classList.contains('card-face-image--flipping')).toBe(true);

    completions[1]?.();
    fixture.detectChanges();
    expect((fixture.nativeElement as HTMLElement).classList.contains('card-face-image--flipping')).toBe(false);
  });

  it('syncs the visible face from the controlled input for hover previews', async () => {
    const fixture = createComponent(cardFixture({
      imageUris: {},
      cardFaces: [
        cardFace('Front', '/face-front.jpg'),
        cardFace('Back', '/face-back.jpg'),
      ],
    }));
    fixture.detectChanges();

    mockGsapFlipAnimation();
    fixture.componentRef.setInput('controlledFlipped', true);
    await Promise.resolve();
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelector('img')?.getAttribute('src')).toBe('/face-back.jpg');
  });

  it('skips GSAP and flips instantly on mobile devices', async () => {
    isMobile.set(true);
    isDesktopLayout.set(false);
    hasCoarsePointer.set(true);
    hasHover.set(false);

    const fixture = createComponent(cardFixture({
      imageUris: {},
      cardFaces: [
        cardFace('Front', '/face-front.jpg'),
        cardFace('Back', '/face-back.jpg'),
      ],
    }));
    fixture.detectChanges();

    const gsapToSpy = vi.spyOn(gsap, 'to');
    vi.spyOn(gsap, 'killTweensOf').mockImplementation(() => undefined);
    vi.spyOn(gsap, 'set').mockImplementation(() => undefined as never);

    const toggle = fixture.nativeElement.querySelector('app-card-face-toggle-button button') as HTMLButtonElement;
    toggle.click();
    await Promise.resolve();
    fixture.detectChanges();

    expect(gsapToSpy).not.toHaveBeenCalled();
    expect(fixture.nativeElement.querySelector('img')?.getAttribute('src')).toBe('/face-back.jpg');
  });

  it('skips GSAP on compact layouts even if the browser reports hover', async () => {
    isDesktopLayout.set(false);
    hasCoarsePointer.set(true);
    hasHover.set(true);

    const fixture = createComponent(cardFixture({
      imageUris: {},
      cardFaces: [
        cardFace('Front', '/face-front.jpg'),
        cardFace('Back', '/face-back.jpg'),
      ],
    }));
    fixture.detectChanges();

    const gsapToSpy = vi.spyOn(gsap, 'to');
    vi.spyOn(gsap, 'killTweensOf').mockImplementation(() => undefined);
    vi.spyOn(gsap, 'set').mockImplementation(() => undefined as never);

    const toggle = fixture.nativeElement.querySelector('app-card-face-toggle-button button') as HTMLButtonElement;
    toggle.click();
    await Promise.resolve();
    fixture.detectChanges();

    expect(gsapToSpy).not.toHaveBeenCalled();
    expect(fixture.nativeElement.querySelector('img')?.getAttribute('src')).toBe('/face-back.jpg');
  });
});

function createComponent(card: Card): ComponentFixture<CardFaceImageComponent> {
  const fixture = TestBed.createComponent(CardFaceImageComponent);
  fixture.componentRef.setInput('card', card);

  return fixture;
}

function mockGsapFlipAnimation(): void {
  vi.spyOn(window, 'requestAnimationFrame').mockImplementation((callback: FrameRequestCallback) => {
    queueMicrotask(() => callback(0));
    return 1;
  });
  vi.spyOn(window, 'cancelAnimationFrame').mockImplementation(() => undefined);
  vi.spyOn(gsap, 'killTweensOf').mockImplementation(() => undefined);
  vi.spyOn(gsap, 'set').mockImplementation(() => undefined as never);
  vi.spyOn(gsap, 'to').mockImplementation((_target, vars) => {
    vars.onComplete?.();
    return {
      kill: vi.fn(),
    } as unknown as gsap.core.Tween;
  });
}

function imagePreloadQueueStub() {
  return {
    preload: () => Promise.resolve(true),
    request: (imageUrl: string | null) => {
      const image = new Image();
      const completed = new Promise<boolean>((resolve) => {
        image.onload = () => resolve(true);
        image.onerror = () => resolve(false);
        image.src = imageUrl ?? '';
      });

      return { completed, cancel: () => undefined };
    },
  };
}

function cardFace(name: string, imageUrl: string, typeLine: string | null = null): CardFace {
  return {
    name,
    manaCost: null,
    typeLine,
    oracleText: null,
    power: null,
    toughness: null,
    loyalty: null,
    colors: [],
    imageUris: { normal: imageUrl },
  };
}

function cardFixture(overrides: Partial<Card> = {}): Card {
  return {
    id: 'card-1',
    scryfallId: 'card-1',
    name: 'Double Faced Card',
    manaCost: '{1}',
    typeLine: 'Artifact',
    oracleText: '',
    colors: [],
    colorIdentity: [],
    legalities: {},
    imageUris: { normal: '/front.jpg' },
    cardFaces: [],
    hasRulings: false,
    allParts: [],
    manaValue: 1,
    producedMana: [],
    prices: {},
    layout: 'normal',
    commanderLegal: true,
    set: 'tst',
    collectorNumber: '1',
    ...overrides,
  };
}
