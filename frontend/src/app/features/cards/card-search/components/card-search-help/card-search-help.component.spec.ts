import { importProvidersFrom } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { ArrowLeft, Ban, BarChart3, Bell, Biohazard, BookmarkPlus, Bug, Building2, Camera, Check, CheckCircle2, ChevronDown, ChevronLeft, ChevronRight, ChevronUp, Circle, CircleHelp, CircleQuestionMark, CircleUserRound, Copy, Crown, Dices, DoorOpen, EllipsisVertical, Eye, EyeOff, FileDown, FileUp, Flag, FlaskConical, Folder, FolderPlus, Ghost, Gift, Globe, Hammer, Heart, HeartHandshake, History, Image, Info, KeyRound, Layers3, LayoutGrid, Library, Link, Link2Off, List, LoaderCircle, Lock, LogIn, LogOut, LucideAngularModule, MapPin, Maximize2, Menu, MessageCircle, MessageSquare, Minus, MoonStar, MoreVertical, MoveDown, MoveUp, Palette, Pencil, Play, Plus, Radiation, RefreshCcw, Repeat, RotateCcw, RotateCw, Save, ScrollText, Search, SearchX, Send, Settings, ShieldAlert, ShieldCheck, Shuffle, Skull, SlidersHorizontal, Sparkles, Square, Sun, Swords, TabletSmartphone, Tickets, Trash, Trash2, TriangleAlert, Trophy, Unlink2, Upload, UserPlus, UserRoundX, Users, Vote, X, Zap } from 'lucide-angular';
import { CardSearchHelpComponent } from './card-search-help.component';

describe('CardSearchHelpComponent', () => {
  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [CardSearchHelpComponent],
      providers: [
        importProvidersFrom(LucideAngularModule.pick({ ArrowLeft, Ban, BarChart3, Bell, Biohazard, BookmarkPlus, Bug, Building2, Camera, Check, CheckCircle2, ChevronDown, ChevronLeft, ChevronRight, ChevronUp, Circle, CircleHelp, CircleQuestionMark, CircleUserRound, Copy, Crown, Dices, DoorOpen, EllipsisVertical, Eye, EyeOff, FileDown, FileUp, Flag, FlaskConical, Folder, FolderPlus, Ghost, Gift, Globe, Hammer, Heart, HeartHandshake, History, Image, Info, KeyRound, Layers3, LayoutGrid, Library, Link, Link2Off, List, LoaderCircle, Lock, LogIn, LogOut, MapPin, Maximize2, Menu, MessageCircle, MessageSquare, Minus, MoonStar, MoreVertical, MoveDown, MoveUp, Palette, Pencil, Play, Plus, Radiation, RefreshCcw, Repeat, RotateCcw, RotateCw, Save, ScrollText, Search, SearchX, Send, Settings, ShieldAlert, ShieldCheck, Shuffle, Skull, SlidersHorizontal, Sparkles, Square, Sun, Swords, TabletSmartphone, Tickets, Trash, Trash2, TriangleAlert, Trophy, Unlink2, Upload, UserPlus, UserRoundX, Users, Vote, X, Zap })),
      ],
    }).compileComponents();
  });

  it('collapses when the user clicks outside the search guide', () => {
    const fixture = TestBed.createComponent(CardSearchHelpComponent);
    const component = fixture.componentInstance;

    component.internalOpen.set(true);
    fixture.detectChanges();

    document.body.dispatchEvent(new Event('pointerdown', { bubbles: true }));

    expect(component.open()).toBe(false);
  });

  it('stays open when the user clicks inside the search guide', () => {
    const fixture = TestBed.createComponent(CardSearchHelpComponent);
    const component = fixture.componentInstance;

    component.internalOpen.set(true);
    fixture.detectChanges();

    fixture.nativeElement.dispatchEvent(new Event('pointerdown', { bubbles: true }));

    expect(component.open()).toBe(true);
  });

  it('emits close requests when controlled externally', () => {
    const fixture = TestBed.createComponent(CardSearchHelpComponent);
    const component = fixture.componentInstance;
    const openChange = vi.fn();
    fixture.componentRef.setInput('open', true);
    fixture.componentRef.setInput('triggerVisible', false);
    fixture.componentRef.instance.openChange.subscribe(openChange);
    fixture.detectChanges();

    document.body.dispatchEvent(new Event('pointerdown', { bubbles: true }));

    expect(openChange).toHaveBeenCalledWith(false);
  });
});
