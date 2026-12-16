// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";

import { ResizableHandle, ResizablePanel, ResizablePanelGroup } from "@/components/ui/resizable";
import { ScrollArea, ScrollBar } from "@/components/ui/scroll-area";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Separator } from "@/components/ui/separator";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Textarea } from "@/components/ui/textarea";
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from "@/components/ui/tooltip";

describe("UI primitives batch B", () => {
  beforeEach(() => {
    Element.prototype.scrollIntoView = vi.fn();
    globalThis.ResizeObserver = class {
      observe() {}
      unobserve() {}
      disconnect() {}
    };
  });
  afterEach(cleanup);

  it("renders ResizablePanelGroup, ResizablePanel, and ResizableHandle with and without handle", () => {
    const { container } = render(
      <ResizablePanelGroup orientation="horizontal">
        <ResizablePanel defaultSize={50}>Left</ResizablePanel>
        <ResizableHandle withHandle />
        <ResizablePanel defaultSize={50}>Right</ResizablePanel>
        <ResizableHandle />
      </ResizablePanelGroup>,
    );
    expect(screen.getByText("Left")).toBeTruthy();
    expect(screen.getByText("Right")).toBeTruthy();
    expect(container.querySelectorAll('[data-slot="resizable-handle"]').length).toBe(2);
  });

  it("renders ScrollArea and horizontal ScrollBar", () => {
    const { container } = render(
      <ScrollArea>
        <div>Scroll content</div>
        <ScrollBar orientation="horizontal" />
      </ScrollArea>,
    );
    expect(screen.getByText("Scroll content")).toBeTruthy();
    expect(container.querySelector('[data-slot="scroll-area"]')).toBeTruthy();
  });

  it("renders Select with popper and item-aligned positions", () => {
    const { rerender } = render(
      <Select open value="a">
        <SelectTrigger size="sm">
          <SelectValue />
        </SelectTrigger>
        <SelectContent position="popper">
          <SelectItem value="a">Alpha</SelectItem>
        </SelectContent>
      </Select>,
    );
    expect(screen.getAllByText("Alpha").length).toBeGreaterThan(0);

    rerender(
      <Select open value="a">
        <SelectTrigger size="default">
          <SelectValue />
        </SelectTrigger>
        <SelectContent position="item-aligned">
          <SelectItem value="a">Alpha</SelectItem>
        </SelectContent>
      </Select>,
    );
    expect(screen.getAllByText("Alpha").length).toBeGreaterThan(0);
  });

  it("renders Separator, Table, Tabs, Textarea, and Tooltip", () => {
    render(
      <>
        <Separator orientation="vertical" />
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Col</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            <TableRow>
              <TableCell>Val</TableCell>
            </TableRow>
          </TableBody>
        </Table>
        <Tabs defaultValue="t1">
          <TabsList variant="line">
            <TabsTrigger value="t1">Tab 1</TabsTrigger>
          </TabsList>
          <TabsContent value="t1">Tab Body</TabsContent>
        </Tabs>
        <Textarea aria-label="Notes" />
        <TooltipProvider>
          <Tooltip open>
            <TooltipTrigger>Hover</TooltipTrigger>
            <TooltipContent>Tip</TooltipContent>
          </Tooltip>
        </TooltipProvider>
      </>,
    );
    expect(screen.getByText("Col")).toBeTruthy();
    expect(screen.getByText("Val")).toBeTruthy();
    expect(screen.getByText("Tab Body")).toBeTruthy();
    expect(screen.getByLabelText("Notes").getAttribute("data-slot")).toBe("textarea");
    expect(screen.getAllByText("Tip").length).toBeGreaterThan(0);
  });
});
