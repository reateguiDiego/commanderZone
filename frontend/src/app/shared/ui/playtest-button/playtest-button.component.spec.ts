import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { vi } from 'vitest';
import { DeviceProfileService } from '../../services/device-profile.service';
import { PlaytestButtonComponent } from './playtest-button.component';

describe('PlaytestButtonComponent', () => {
  const isDesktop = signal(true);
  const isDesktopLayout = signal(true);
  const hasHover = signal(true);

  beforeEach(async () => {
    isDesktop.set(true);
    isDesktopLayout.set(true);
    hasHover.set(true);
    await TestBed.configureTestingModule({
      imports: [PlaytestButtonComponent],
      providers: [{ provide: DeviceProfileService, useValue: { isDesktop, isDesktopLayout, hasHover } }],
    }).compileComponents();
  });

  afterEach(() => vi.useRealTimers());

  it('only shows the button on desktop layouts with hover', () => {
    const fixture = TestBed.createComponent(PlaytestButtonComponent);
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('button')).not.toBeNull();
    hasHover.set(false);
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('button')).toBeNull();
    hasHover.set(true);
    isDesktopLayout.set(false);
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('button')).toBeNull();
    isDesktopLayout.set(true);
    isDesktop.set(false);
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('button')).toBeNull();
  });

  it('shows and dismisses the coming soon notice', () => {
    vi.useFakeTimers();
    const fixture = TestBed.createComponent(PlaytestButtonComponent);
    fixture.detectChanges();
    (fixture.nativeElement.querySelector('button') as HTMLButtonElement).click();
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('[role="status"]')?.textContent).toContain('Coming soon');
    vi.advanceTimersByTime(3000);
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('[role="status"]')?.textContent).not.toContain('Coming soon');
  });
});
