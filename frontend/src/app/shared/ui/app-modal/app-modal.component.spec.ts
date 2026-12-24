import { importProvidersFrom } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { ArrowLeft, LucideAngularModule, X } from 'lucide-angular';
import { AppModalComponent } from './app-modal.component';

describe('AppModalComponent', () => {
  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [AppModalComponent],
      providers: [importProvidersFrom(LucideAngularModule.pick({ ArrowLeft, X }))],
    }).compileComponents();
  });

  it('only uses the browser top layer when requested and supported', () => {
    const fixture = TestBed.createComponent(AppModalComponent);
    fixture.componentRef.setInput('open', true);
    fixture.detectChanges();

    const backdrop = fixture.nativeElement.querySelector('.modal-backdrop') as HTMLElement;
    expect(backdrop.hasAttribute('popover')).toBe(false);

    fixture.componentRef.setInput('useTopLayer', true);
    fixture.detectChanges();
    expect(backdrop.getAttribute('popover')).toBe(fixture.componentInstance.supportsTopLayer ? 'manual' : null);
  });

  it('can provide an accessible label without rendering a visible title row', () => {
    const fixture = TestBed.createComponent(AppModalComponent);
    fixture.componentRef.setInput('open', true);
    fixture.componentRef.setInput('ariaLabel', 'Select print version');
    fixture.detectChanges();

    const dialog = fixture.nativeElement.querySelector('[role="dialog"]') as HTMLElement;

    expect(dialog.getAttribute('aria-label')).toBe('Select print version');
    expect(fixture.nativeElement.querySelector('.modal-title-row')).toBeNull();
  });

  it('reserves header space when the close button is visible', () => {
    const fixture = TestBed.createComponent(AppModalComponent);
    fixture.componentRef.setInput('open', true);
    fixture.componentRef.setInput('title', 'Player disconnected');
    fixture.componentRef.setInput(
      'message',
      'A long message that should wrap before it reaches the close button.',
    );
    fixture.componentRef.setInput('showCloseButton', true);
    fixture.detectChanges();

    const panel = fixture.nativeElement.querySelector('.modal-panel') as HTMLElement;
    const header = fixture.nativeElement.querySelector('header') as HTMLElement;

    expect(panel.classList).toContain('modal-panel-has-close-button');
    expect(getComputedStyle(header).paddingInlineEnd).toBe('3.35rem');
  });

  it('can render a header image after the message and centered in the modal body', () => {
    const fixture = TestBed.createComponent(AppModalComponent);
    fixture.componentRef.setInput('open', true);
    fixture.componentRef.setInput('title', 'Content not allowed');
    fixture.componentRef.setInput('message', 'Please keep the conversation respectful.');
    fixture.componentRef.setInput('headerImageSrc', 'https://example.test/counterspell.jpg');
    fixture.componentRef.setInput('headerImagePlacement', 'body-centered');
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelector('.modal-header-image')).toBeNull();
    expect(fixture.nativeElement.querySelector('.modal-body-image-centered')).not.toBeNull();
  });

  it('locks body scroll while open and restores it when closed', () => {
    const fixture = TestBed.createComponent(AppModalComponent);
    const scrollToSpy = vi.spyOn(window, 'scrollTo').mockImplementation(() => undefined);
    document.documentElement.style.overflow = '';
    document.body.style.overflow = '';
    document.body.style.position = '';
    document.body.style.paddingRight = '';

    fixture.componentRef.setInput('open', true);
    fixture.detectChanges();
    expect(document.documentElement.style.overflow).toBe('hidden');
    expect(document.body.style.overflow).toBe('hidden');
    expect(document.body.style.position).toBe('');
    expect(document.body.style.paddingRight).toBe('');

    fixture.componentRef.setInput('open', false);
    fixture.detectChanges();
    expect(document.documentElement.style.overflow).toBe('');
    expect(document.body.style.overflow).toBe('');
    expect(document.body.style.position).toBe('');
    expect(document.body.style.paddingRight).toBe('');
    scrollToSpy.mockRestore();
  });

  it('compensates for the scrollbar width while body scroll is locked', () => {
    const fixture = TestBed.createComponent(AppModalComponent);
    const html = document.documentElement;
    const viewportWidthDescriptor = Object.getOwnPropertyDescriptor(window, 'innerWidth');
    const clientWidthDescriptor = Object.getOwnPropertyDescriptor(html, 'clientWidth');
    const bodyPaddingRight = document.body.style.paddingRight;

    try {
      Object.defineProperty(window, 'innerWidth', { configurable: true, value: 1200 });
      Object.defineProperty(html, 'clientWidth', { configurable: true, value: 1184 });
      document.body.style.paddingRight = '8px';

      fixture.componentRef.setInput('open', true);
      fixture.detectChanges();

      expect(document.body.style.paddingRight).toBe('24px');

      fixture.componentRef.setInput('open', false);
      fixture.detectChanges();

      expect(document.body.style.paddingRight).toBe('8px');
    } finally {
      fixture.componentRef.setInput('open', false);
      fixture.detectChanges();
      document.body.style.paddingRight = bodyPaddingRight;

      if (viewportWidthDescriptor) {
        Object.defineProperty(window, 'innerWidth', viewportWidthDescriptor);
      } else {
        Reflect.deleteProperty(window, 'innerWidth');
      }
      if (clientWidthDescriptor) {
        Object.defineProperty(html, 'clientWidth', clientWidthDescriptor);
      } else {
        Reflect.deleteProperty(html, 'clientWidth');
      }
    }
  });

  it('keeps the page fixed when the root already reserves a scrollbar gutter', () => {
    const fixture = TestBed.createComponent(AppModalComponent);
    const html = document.documentElement;
    const originalGutter = html.style.getPropertyValue('scrollbar-gutter');
    const originalPadding = document.body.style.paddingRight;
    const viewportWidth = Object.getOwnPropertyDescriptor(window, 'innerWidth');
    const clientWidth = Object.getOwnPropertyDescriptor(html, 'clientWidth');
    const scrollY = Object.getOwnPropertyDescriptor(window, 'scrollY');
    const scrollTo = vi.spyOn(window, 'scrollTo').mockImplementation(() => undefined);

    try {
      html.style.setProperty('scrollbar-gutter', 'stable');
      Object.defineProperty(window, 'innerWidth', { configurable: true, value: 1200 });
      Object.defineProperty(html, 'clientWidth', { configurable: true, value: 1184 });
      Object.defineProperty(window, 'scrollY', { configurable: true, value: 120 });
      document.body.style.paddingRight = '8px';

      fixture.componentRef.setInput('open', true);
      fixture.detectChanges();
      expect(document.body.style.paddingRight).toBe('8px');

      fixture.componentRef.setInput('open', false);
      fixture.detectChanges();
      expect(scrollTo).not.toHaveBeenCalled();
    } finally {
      fixture.componentRef.setInput('open', false);
      fixture.detectChanges();
      html.style.setProperty('scrollbar-gutter', originalGutter);
      document.body.style.paddingRight = originalPadding;
      if (viewportWidth) Object.defineProperty(window, 'innerWidth', viewportWidth);
      else Reflect.deleteProperty(window, 'innerWidth');
      if (clientWidth) Object.defineProperty(html, 'clientWidth', clientWidth);
      else Reflect.deleteProperty(html, 'clientWidth');
      if (scrollY) Object.defineProperty(window, 'scrollY', scrollY);
      else Reflect.deleteProperty(window, 'scrollY');
      scrollTo.mockRestore();
    }
  });

  it('can open without locking body scroll', () => {
    const fixture = TestBed.createComponent(AppModalComponent);
    document.documentElement.style.overflow = '';
    document.body.style.overflow = '';
    document.body.style.position = '';

    fixture.componentRef.setInput('lockBodyScroll', false);
    fixture.componentRef.setInput('open', true);
    fixture.detectChanges();

    expect(document.documentElement.style.overflow).toBe('');
    expect(document.body.style.overflow).toBe('');
    expect(document.body.style.position).toBe('');
  });

  it('emits back when the optional header back button is clicked', () => {
    const fixture = TestBed.createComponent(AppModalComponent);
    const emitted = vi.fn();
    fixture.componentRef.setInput('open', true);
    fixture.componentRef.setInput('title', 'Settings');
    fixture.componentRef.setInput('showBackButton', true);
    fixture.componentInstance.back.subscribe(emitted);
    fixture.detectChanges();

    fixture.nativeElement.querySelector('.modal-back-button button').click();

    expect(emitted).toHaveBeenCalledOnce();
  });

  it('emits header action from the optional title row action', () => {
    const fixture = TestBed.createComponent(AppModalComponent);
    const emitted = vi.fn();
    fixture.componentRef.setInput('open', true);
    fixture.componentRef.setInput('title', 'Settings');
    fixture.componentRef.setInput('showHeaderAction', true);
    fixture.componentRef.setInput('headerActionLabel', 'Upload image');
    fixture.componentInstance.headerAction.subscribe(emitted);
    fixture.detectChanges();

    fixture.nativeElement.querySelector('.modal-header-action').click();

    expect(emitted).toHaveBeenCalledOnce();
  });

  it('can disable the secondary action while a request is pending', () => {
    const fixture = TestBed.createComponent(AppModalComponent);
    fixture.componentRef.setInput('open', true);
    fixture.componentRef.setInput('secondaryLabel', 'Cancel');
    fixture.componentRef.setInput('secondaryDisabled', true);
    fixture.detectChanges();

    const secondaryButton = fixture.nativeElement.querySelector('footer .secondary-button') as HTMLButtonElement;

    expect(secondaryButton.disabled).toBe(true);
  });

  it('can close from the backdrop when enabled', () => {
    const fixture = TestBed.createComponent(AppModalComponent);
    const emitted = vi.fn();
    fixture.componentRef.setInput('open', true);
    fixture.componentRef.setInput('closeOnBackdrop', true);
    fixture.componentInstance.close.subscribe(emitted);
    fixture.detectChanges();

    fixture.nativeElement.querySelector('.modal-backdrop').click();

    expect(emitted).toHaveBeenCalledOnce();
  });

  it('does not close from the panel click when backdrop closing is enabled', () => {
    const fixture = TestBed.createComponent(AppModalComponent);
    const emitted = vi.fn();
    fixture.componentRef.setInput('open', true);
    fixture.componentRef.setInput('closeOnBackdrop', true);
    fixture.componentInstance.close.subscribe(emitted);
    fixture.detectChanges();

    fixture.nativeElement.querySelector('.modal-panel').click();

    expect(emitted).not.toHaveBeenCalled();
  });

  it('supports a split footer with tertiary cancel and primary secondary action', () => {
    const fixture = TestBed.createComponent(AppModalComponent);
    const tertiary = vi.fn();
    const secondary = vi.fn();
    fixture.componentRef.setInput('open', true);
    fixture.componentRef.setInput('showTertiary', true);
    fixture.componentRef.setInput('tertiaryLabel', 'Cancel');
    fixture.componentRef.setInput('secondaryLabel', 'Bottom');
    fixture.componentRef.setInput('secondaryVariant', 'primary');
    fixture.componentRef.setInput('primaryLabel', 'Top');
    fixture.componentRef.setInput('footerLayout', 'split');
    fixture.componentInstance.tertiary.subscribe(tertiary);
    fixture.componentInstance.secondary.subscribe(secondary);
    fixture.detectChanges();

    const buttons = fixture.nativeElement.querySelectorAll('footer button');
    buttons[0].click();
    buttons[1].click();

    expect(tertiary).toHaveBeenCalledOnce();
    expect(secondary).toHaveBeenCalledOnce();
  });
});
