package onvif

import (
	"fmt"
	"html"
	"time"
)

type MotionEvent struct {
	Stream    string
	Motion    bool
	Operation string // "Initialized" or "Changed"
	Time      time.Time
}

func GetEventsServiceCapabilitiesResponse() []byte {
	e := NewExtEnvelope()
	e.Append(`<tev:GetServiceCapabilitiesResponse>
	<tev:Capabilities WSSubscriptionPolicySupport="false" WSPullPointSupport="true" WSPausableSubscriptionManagerInterfaceSupport="false" MaxNotificationProducers="0" MaxPullPoints="32" PersistentNotificationStorage="false"/>
</tev:GetServiceCapabilitiesResponse>`)
	return e.Bytes()
}

func GetEventPropertiesResponse() []byte {
	e := NewExtEnvelope()
	e.Append(`<tev:GetEventPropertiesResponse>
	<tev:TopicNamespaceLocation>http://www.onvif.org/onvif/ver10/topics/topicns.xml</tev:TopicNamespaceLocation>
	<wsnt:FixedTopicSet>true</wsnt:FixedTopicSet>
	<wstop:TopicSet>
		<tns1:RuleEngine wstop:topic="false">
			<CellMotionDetector wstop:topic="false">
				<Motion wstop:topic="true">
					<tt:MessageDescription IsProperty="true">
						<tt:Source>
							<tt:SimpleItemDescription Name="VideoSourceConfigurationToken" Type="tt:ReferenceToken"/>
							<tt:SimpleItemDescription Name="VideoAnalyticsConfigurationToken" Type="tt:ReferenceToken"/>
							<tt:SimpleItemDescription Name="Rule" Type="xsd:string"/>
						</tt:Source>
						<tt:Data>
							<tt:SimpleItemDescription Name="IsMotion" Type="xsd:boolean"/>
						</tt:Data>
					</tt:MessageDescription>
				</Motion>
			</CellMotionDetector>
		</tns1:RuleEngine>
	</wstop:TopicSet>
	<wsnt:TopicExpressionDialect>http://www.onvif.org/ver10/tev/topicExpression/ConcreteSet</wsnt:TopicExpressionDialect>
	<wsnt:TopicExpressionDialect>http://docs.oasis-open.org/wsn/t-1/TopicExpression/Concrete</wsnt:TopicExpressionDialect>
	<tev:MessageContentFilterDialect>http://www.onvif.org/ver10/tev/messageContentFilter/ItemFilter</tev:MessageContentFilterDialect>
	<tev:MessageContentSchemaLocation>http://www.onvif.org/onvif/ver10/schema/onvif.xsd</tev:MessageContentSchemaLocation>
</tev:GetEventPropertiesResponse>`)
	return e.Bytes()
}

func CreatePullPointSubscriptionResponse(subAddr string, now, termination time.Time) []byte {
	e := NewExtEnvelope()
	e.Appendf(`<tev:CreatePullPointSubscriptionResponse>
	<tev:SubscriptionReference>
		<wsa:Address>%s</wsa:Address>
	</tev:SubscriptionReference>
	<wsnt:CurrentTime>%s</wsnt:CurrentTime>
	<wsnt:TerminationTime>%s</wsnt:TerminationTime>
</tev:CreatePullPointSubscriptionResponse>`,
		html.EscapeString(subAddr),
		now.UTC().Format(time.RFC3339),
		termination.UTC().Format(time.RFC3339),
	)
	return e.Bytes()
}

func PullMessagesResponse(now, termination time.Time, events []MotionEvent) []byte {
	e := NewExtEnvelope()
	e.Appendf(`<tev:PullMessagesResponse>
	<tev:CurrentTime>%s</tev:CurrentTime>
	<tev:TerminationTime>%s</tev:TerminationTime>`,
		now.UTC().Format(time.RFC3339),
		termination.UTC().Format(time.RFC3339),
	)
	for _, ev := range events {
		op := ev.Operation
		if op == "" {
			op = "Changed"
		}
		ts := ev.Time
		if ts.IsZero() {
			ts = now
		}
		val := "false"
		if ev.Motion {
			val = "true"
		}
		e.Appendf(`
	<wsnt:NotificationMessage>
		<wsnt:Topic Dialect="http://www.onvif.org/ver10/tev/topicExpression/ConcreteSet">tns1:RuleEngine/CellMotionDetector/Motion</wsnt:Topic>
		<wsnt:Message>
			<tt:Message UtcTime="%s" PropertyOperation="%s">
				<tt:Source>
					<tt:SimpleItem Name="VideoSourceConfigurationToken" Value="%s"/>
					<tt:SimpleItem Name="VideoAnalyticsConfigurationToken" Value="vac"/>
					<tt:SimpleItem Name="Rule" Value="MyMotionDetectorRule"/>
				</tt:Source>
				<tt:Data>
					<tt:SimpleItem Name="IsMotion" Value="%s"/>
				</tt:Data>
			</tt:Message>
		</wsnt:Message>
	</wsnt:NotificationMessage>`,
			ts.UTC().Format(time.RFC3339),
			op,
			html.EscapeString(ev.Stream),
			val,
		)
	}
	e.Append(`
</tev:PullMessagesResponse>`)
	return e.Bytes()
}

func RenewResponse(now, termination time.Time) []byte {
	e := NewExtEnvelope()
	e.Appendf(`<wsnt:RenewResponse>
	<wsnt:TerminationTime>%s</wsnt:TerminationTime>
	<wsnt:CurrentTime>%s</wsnt:CurrentTime>
</wsnt:RenewResponse>`,
		termination.UTC().Format(time.RFC3339),
		now.UTC().Format(time.RFC3339),
	)
	return e.Bytes()
}

func UnsubscribeResponse() []byte {
	e := NewExtEnvelope()
	e.Append(`<wsnt:UnsubscribeResponse />`)
	return e.Bytes()
}

func SetSynchronizationPointResponse() []byte {
	e := NewExtEnvelope()
	e.Append(`<tev:SetSynchronizationPointResponse />`)
	return e.Bytes()
}

func FormatSubAddress(host, subID string) string {
	return fmt.Sprintf("http://%s/onvif/event_service?sub=%s", host, subID)
}
