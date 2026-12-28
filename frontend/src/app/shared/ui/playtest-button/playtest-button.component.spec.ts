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

  it('emits a playtest action when clicked', () => {
    const fixture = TestBed.createComponent(PlaytestButtonComponent);
    const playtest = vi.fn();
    fixture.componentInstance.playtest.subscribe(playtest);
    fixture.detectChanges();
    (fixture.nativeElement.querySelector('button') as HTMLButtonElement).click();
    expect(playtest).toHaveBeenCalledOnce();
  });
});
