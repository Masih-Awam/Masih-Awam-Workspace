// @vitest-environment jsdom
import { afterEach, describe, expect, it } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Checkbox } from "@/components/ui/checkbox";
import {
  ContextMenu,
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuSeparator,
  ContextMenuTrigger,
} from "@/components/ui/context-menu";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";

describe("UI primitives batch A", () => {
  afterEach(cleanup);

  it("renders Badge default and asChild variants", () => {
    render(
      <>
        <Badge variant="secondary">Two</Badge>
        <Badge asChild variant="destructive">
          <a href="#x">LinkBadge</a>
        </Badge>
      </>,
    );
    expect(screen.getByText("Two").getAttribute("data-slot")).toBe("badge");
    expect(screen.getByRole("link", { name: "LinkBadge" }).getAttribute("data-variant")).toBe("destructive");
  });

  it("uses contrast-safe destructive surface tokens on Button and Badge variants", () => {
    render(
      <>
        <Button variant="destructive">Delete</Button>
        <Badge variant="destructive">Blocked</Badge>
      </>,
    );
    for (const el of [screen.getByRole("button", { name: "Delete" }), screen.getByText("Blocked")]) {
      expect(el.className).toContain("bg-destructive-solid");
      expect(el.className).toContain("text-destructive-solid-foreground");
      expect(el.className).not.toContain("text-white");
      expect(el.className).not.toContain("dark:hover:bg-red-500");
    }
  });

  it("renders Button default and asChild variants", () => {
    render(
      <>
        <Button variant="outline" size="sm">
          Click
        </Button>
        <Button asChild size="icon-xs">
          <a href="#btn">Go</a>
        </Button>
      </>,
    );
    expect(screen.getByRole("button", { name: "Click" }).getAttribute("data-size")).toBe("sm");
    expect(screen.getByRole("link", { name: "Go" }).getAttribute("data-slot")).toBe("button");
  });

  it("renders Card family components", () => {
    render(
      <Card className="extra">
        <CardHeader>
          <CardTitle>Title</CardTitle>
          <CardDescription>Desc</CardDescription>
        </CardHeader>
        <CardContent>Body</CardContent>
      </Card>,
    );
    expect(screen.getByText("Title")).toBeTruthy();
    expect(screen.getByText("Desc")).toBeTruthy();
    expect(screen.getByText("Body")).toBeTruthy();
  });

  it("renders Checkbox and toggles checked state", () => {
    render(<Checkbox aria-label="Agree" />);
    const box = screen.getByRole("checkbox", { name: "Agree" });
    fireEvent.click(box);
    expect(box.getAttribute("data-state")).toBe("checked");
  });

  it("renders ContextMenu and opens content on contextMenu event", () => {
    render(
      <ContextMenu>
        <ContextMenuTrigger>Right click me</ContextMenuTrigger>
        <ContextMenuContent>
          <ContextMenuItem inset variant="destructive">
            Delete
          </ContextMenuItem>
          <ContextMenuSeparator />
        </ContextMenuContent>
      </ContextMenu>,
    );
    const trigger = screen.getByText("Right click me");
    fireEvent.contextMenu(trigger, { clientX: 10, clientY: 10 });
    expect(screen.getByText("Delete")).toBeTruthy();
  });

  it("renders Dialog with showCloseButton=true and showCloseButton=false", () => {
    const { rerender } = render(
      <Dialog open>
        <DialogContent showCloseButton>
          <DialogHeader>
            <DialogTitle>DTitle</DialogTitle>
            <DialogDescription>DDesc</DialogDescription>
          </DialogHeader>
          <DialogFooter showCloseButton>
            <span>Footer</span>
          </DialogFooter>
        </DialogContent>
      </Dialog>,
    );
    expect(screen.getByText("DTitle")).toBeTruthy();
    expect(screen.getAllByText("Close").length).toBeGreaterThan(0);

    rerender(
      <Dialog open>
        <DialogContent showCloseButton={false}>
          <DialogFooter showCloseButton={false}>
            <span>Only</span>
          </DialogFooter>
        </DialogContent>
      </Dialog>,
    );
    expect(screen.getByText("Only")).toBeTruthy();
  });

  it("renders DropdownMenu open with items, label, separator, radio group", () => {
    render(
      <DropdownMenu open>
        <DropdownMenuTrigger>OpenMenu</DropdownMenuTrigger>
        <DropdownMenuContent>
          <DropdownMenuLabel inset>Account</DropdownMenuLabel>
          <DropdownMenuItem inset variant="destructive">
            Remove
          </DropdownMenuItem>
          <DropdownMenuSeparator />
          <DropdownMenuRadioGroup value="a">
            <DropdownMenuRadioItem value="a">Opt A</DropdownMenuRadioItem>
          </DropdownMenuRadioGroup>
        </DropdownMenuContent>
      </DropdownMenu>,
    );
    expect(screen.getByText("Account")).toBeTruthy();
    expect(screen.getByText("Remove")).toBeTruthy();
    expect(screen.getByText("Opt A")).toBeTruthy();
  });

  it("renders Input and Label", () => {
    render(
      <>
        <Label htmlFor="f">Field</Label>
        <Input id="f" type="text" />
      </>,
    );
    expect(screen.getByLabelText("Field").getAttribute("data-slot")).toBe("input");
  });
});
