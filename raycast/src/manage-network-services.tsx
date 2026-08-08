import { Action, ActionPanel, Alert, Color, confirmAlert, Icon, Keyboard, List, showToast, Toast } from "@raycast/api";
import { useCallback, useEffect, useMemo, useState } from "react";
import {
  errorMessage,
  getNetworkServices,
  getWorkSites,
  NetworkService,
  PAC_URL,
  README_URL,
  runPacCommand,
  WorkSite,
} from "./network-services";

function accessoriesFor(service: NetworkService): List.Item.Accessory[] {
  const accessories: List.Item.Accessory[] = [];
  if (service.active) accessories.push({ tag: { value: "Active", color: Color.Blue } });
  if (service.personalTailscale) accessories.push({ tag: { value: "Personal", color: Color.Purple } });
  if (service.workPacEnabled) {
    accessories.push({ tag: { value: "Work PAC", color: Color.Green } });
  } else if (service.otherPacEnabled) {
    accessories.push({ tag: { value: "Other PAC", color: Color.Orange } });
  } else {
    accessories.push({ tag: { value: "PAC Off", color: Color.SecondaryText } });
  }
  if (service.hasSavedState) accessories.push({ tag: { value: "Saved", color: Color.Yellow } });
  return accessories;
}

function subtitleFor(service: NetworkService): string {
  const parts = [service.device ? `Device ${service.device}` : "No hardware device"];
  if (service.serviceDisabled) parts.push("service disabled");
  if (service.otherPacEnabled && service.proxyUrl) parts.push(service.proxyUrl);
  if (service.personalTailscale) parts.push("personal tailnet network service");
  return parts.join(" • ");
}

export default function Command() {
  const [services, setServices] = useState<NetworkService[]>([]);
  const [sites, setSites] = useState<WorkSite[]>([]);
  const [isLoading, setIsLoading] = useState(true);
  const [loadError, setLoadError] = useState<string>();

  const reload = useCallback(async () => {
    setIsLoading(true);
    try {
      const [nextServices, nextSites] = await Promise.all([getNetworkServices(), getWorkSites()]);
      setServices(nextServices);
      setSites(nextSites);
      setLoadError(undefined);
    } catch (error) {
      setLoadError(errorMessage(error));
    } finally {
      setIsLoading(false);
    }
  }, []);

  useEffect(() => {
    void reload();
  }, [reload]);

  const activeServices = useMemo(() => services.filter((service) => service.active), [services]);
  const otherServices = useMemo(() => services.filter((service) => !service.active), [services]);
  const hasAnySavedState = services.some((service) => service.hasSavedState);

  const mutate = useCallback(
    async (command: "enable" | "restore" | "disable" | "restore-all", service?: NetworkService) => {
      const toast = await showToast({
        style: Toast.Style.Animated,
        title: command === "enable" ? "Assigning work PAC…" : "Updating proxy settings…",
        message: service?.name,
      });
      try {
        await runPacCommand(command, service?.name);
        toast.style = Toast.Style.Success;
        toast.title =
          command === "enable"
            ? "Work PAC assigned"
            : command === "restore" || command === "restore-all"
              ? "Previous settings restored"
              : "Automatic proxy disabled";
        toast.message = service?.name;
        await reload();
      } catch (error) {
        toast.style = Toast.Style.Failure;
        toast.title = "Could not update proxy settings";
        toast.message = errorMessage(error);
      }
    },
    [reload],
  );

  const enable = useCallback(
    async (service: NetworkService) => {
      if (service.personalTailscale) {
        const confirmed = await confirmAlert({
          icon: Icon.Warning,
          title: "Assign PAC to the personal Tailscale service?",
          message: "This service belongs to the personal tailnet and normally should remain untouched.",
          primaryAction: { title: "Assign Anyway", style: Alert.ActionStyle.Destructive },
        });
        if (!confirmed) return;
      } else if (service.otherPacEnabled) {
        const confirmed = await confirmAlert({
          icon: Icon.Warning,
          title: `Replace the PAC on ${service.name}?`,
          message: `The existing PAC (${service.proxyUrl}) will be saved and can be restored from this extension.`,
          primaryAction: { title: "Save and Replace" },
        });
        if (!confirmed) return;
      }
      await mutate("enable", service);
    },
    [mutate],
  );

  function actionsFor(service: NetworkService) {
    const primaryAction = service.workPacEnabled ? (
      service.hasSavedState ? (
        <Action
          title="Restore Previous PAC Settings"
          icon={Icon.ArrowCounterClockwise}
          onAction={() => void mutate("restore", service)}
        />
      ) : (
        <Action
          title="Disable Automatic Proxy"
          icon={Icon.XMarkCircle}
          onAction={() => void mutate("disable", service)}
        />
      )
    ) : (
      <Action title="Assign Work PAC" icon={Icon.CheckCircle} onAction={() => void enable(service)} />
    );

    return (
      <ActionPanel title={service.name}>
        <ActionPanel.Section>
          {primaryAction}
          {service.hasSavedState && !service.workPacEnabled ? (
            <Action
              title="Restore Saved PAC Settings"
              icon={Icon.ArrowCounterClockwise}
              onAction={() => void mutate("restore", service)}
            />
          ) : null}
        </ActionPanel.Section>
        <ActionPanel.Section title="Routing">
          <Action
            title="Refresh Network Services"
            icon={Icon.ArrowClockwise}
            shortcut={Keyboard.Shortcut.Common.Refresh}
            onAction={() => void reload()}
          />
          {hasAnySavedState ? (
            <Action
              title="Restore All Saved Services"
              icon={Icon.ArrowCounterClockwise}
              shortcut={{ modifiers: ["cmd", "shift"], key: "r" }}
              onAction={() => void mutate("restore-all")}
            />
          ) : null}
        </ActionPanel.Section>
        {sites.length > 0 ? (
          <ActionPanel.Section title="Work Sites">
            {sites.map((site, index) => (
              <Action.OpenInBrowser
                key={site.url}
                title={`Open ${site.title}`}
                url={site.url}
                shortcut={index < 9 ? ({ modifiers: ["cmd"], key: String(index + 1) } as Keyboard.Shortcut) : undefined}
              />
            ))}
          </ActionPanel.Section>
        ) : null}
        <ActionPanel.Section title="Setup">
          <Action.CopyToClipboard title="Copy PAC URL" content={PAC_URL} />
          <Action.OpenInBrowser title="Open Work Tailnet README" url={README_URL} icon={Icon.Document} />
        </ActionPanel.Section>
      </ActionPanel>
    );
  }

  function item(service: NetworkService) {
    return (
      <List.Item
        key={service.name}
        icon={{
          source: service.workPacEnabled ? Icon.CheckCircle : service.personalTailscale ? Icon.Warning : Icon.Globe,
          tintColor: service.workPacEnabled
            ? Color.Green
            : service.personalTailscale
              ? Color.Yellow
              : Color.SecondaryText,
        }}
        title={service.name}
        subtitle={subtitleFor(service)}
        accessories={accessoriesFor(service)}
        actions={actionsFor(service)}
      />
    );
  }

  return (
    <List isLoading={isLoading} navigationTitle="Work Tailnet Routing" searchBarPlaceholder="Filter network services…">
      {loadError ? (
        <List.EmptyView
          icon={Icon.Warning}
          title="Could Not Read Network Services"
          description={loadError}
          actions={
            <ActionPanel>
              <Action title="Try Again" icon={Icon.ArrowClockwise} onAction={() => void reload()} />
            </ActionPanel>
          }
        />
      ) : null}
      {activeServices.length > 0 ? (
        <List.Section title="Active Network Service" subtitle="Used for the current default route">
          {activeServices.map(item)}
        </List.Section>
      ) : null}
      <List.Section title="Other Network Services" subtitle="Configured in macOS Network settings">
        {otherServices.map(item)}
      </List.Section>
    </List>
  );
}
