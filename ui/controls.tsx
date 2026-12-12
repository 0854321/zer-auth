import { Canvas, Image, Path2D, Text, View, reduceMotion, safeArea, token, type JSX } from "nsh";
import { Button, Input, type InputProps } from "nsh/base";
import appIcon from "../assets/icon.png";

export const popupClass = "min-w-[180px] gap-0.5 rounded-lg border border-border bg-background p-1";
export const backdropClass = "bg-black/25";
export const menuItemClass = "min-h-10 flex-row items-center gap-2 rounded px-2.5 hover:bg-muted active:bg-muted focus:bg-muted";

export function Brand() {
  return (
    <View class="flex-row items-center gap-2">
      <Image src={appIcon} class="size-7 rounded-md" />
      <Text class="text-lg font-semibold text-foreground">ZerAuth</Text>
    </View>
  );
}

export function Mark(props: { value: string }) {
  return (
    <View class="size-6 shrink-0 items-center justify-center rounded bg-muted">
      <Text class="text-[11px] font-semibold text-foreground">{props.value}</Text>
    </View>
  );
}

export function FingerprintMark() {
  return (
    <View class="size-16 items-center justify-center rounded-3xl bg-muted">
      <Canvas class="size-8" draw={(context) => {
        context.scale(4 / 3, 4 / 3);
        context.strokeStyle = token("foreground");
        context.lineWidth = 1.4;
        context.lineCap = "round";
        context.stroke(new Path2D(
          "M3.5 11a8.5 8.5 0 0 1 17-1M3.5 15v2M7 19v-7a5 5 0 0 1 10 0v3c0 2 .6 3 1.5 4"
          + "M10 21c.7-2 1-4 1-6v-3a1 1 0 0 1 2 0v3c0 3 .6 5 1.4 6M20.5 13v2.5",
        ));
      }} />
    </View>
  );
}

export function Action(props: {
  id: string;
  label: string;
  glyph?: string;
  variant?: "primary" | "quiet" | "choice";
  selected?: boolean;
  disabled?: boolean;
  touch?: boolean;
  onPress: () => void;
}) {
  const primary = props.variant === "primary";
  const quiet = props.variant === "quiet";
  const choice = props.variant === "choice";
  const size = props.touch ? "min-h-11 min-w-11 px-3 py-2"
    : quiet ? "h-9 min-w-9 px-1.5" : choice ? "min-h-8 flex-1 px-2" : "h-9 min-w-9 px-3";
  const base = primary ? "border-primary bg-primary"
    : quiet ? "border-transparent hover:bg-muted"
    : choice ? "border-transparent" : "border-border bg-background hover:bg-muted";
  return (
    <Button
      testID={props.id}
      accessibilityLabel={props.label}
      disabled={props.disabled}
      selected={props.selected}
      onPress={props.onPress}
      class={`shrink-0 flex-row items-center justify-center gap-1.5 rounded-md border active:opacity-75 disabled:opacity-50 ${size} ${base}`}
      classList={{ "border-border bg-background": choice && props.selected }}
      activeStyle={{ transform: [{ scale: reduceMotion() ? 1 : 0.975 }] }}
    >
      <Text class={`text-[13px] font-medium ${primary ? "text-primary-foreground" : "text-foreground"}`}>
        {props.glyph ?? props.label}
      </Text>
    </Button>
  );
}

export function TextInput(props: InputProps) {
  return (
    <Input
      testID={props.testID}
      accessibilityLabel={props.accessibilityLabel}
      placeholder={props.placeholder}
      value={props.value}
      onChange={props.onChange}
      onSubmit={props.onSubmit}
      masked={props.masked}
      multiline={props.multiline}
      keyboardType={props.keyboardType}
      maxLength={props.maxLength ?? 4096}
      autoCorrect={false}
      autoCapitalize="none"
      autoComplete={props.autoComplete}
      class={`${props.multiline ? "h-28 p-3" : "h-10 px-3"} rounded-md border border-border bg-background text-sm text-foreground placeholder:text-muted-foreground focus:border-foreground`}
    />
  );
}

export function Field(props: InputProps & { label: string; accessory?: JSX.Element }) {
  return (
    <View class="gap-2">
      <View class="flex-row items-center justify-between gap-2">
        <Text class="text-[13px] font-medium text-foreground">{props.label}</Text>
        {props.accessory}
      </View>
      <TextInput {...props} accessibilityLabel={props.label} />
    </View>
  );
}

export function Feedback(props: { text: string }) {
  return (
    <If when={props.text}>
      <Text testID="error" class="text-xs leading-[18px] text-destructive" android={{ accessibilityLiveRegion: "polite" }}>
        {props.text}
      </Text>
    </If>
  );
}

export function Notice(props: { text: string }) {
  return (
    <If when={props.text}>
      <View class="absolute right-5 left-5 z-10 items-center" style={{ bottom: safeArea().bottom + 16, pointerEvents: "none" }}>
        <Text testID="notice" class="w-full max-w-[560px] rounded-lg bg-primary p-3 text-[13px] text-primary-foreground"
          android={{ accessibilityLiveRegion: "polite" }}>
          {props.text}
        </Text>
      </View>
    </If>
  );
}
