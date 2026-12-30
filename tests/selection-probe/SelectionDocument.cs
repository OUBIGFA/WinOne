using System.Windows.Automation;
using System.Windows.Automation.Peers;
using System.Windows.Automation.Provider;
using System.Windows.Interop;
using System.Text.Json;

// A virtual document can publish a selection on a nested group while its own
// provider has no ranges. Let WPF provide the real text, geometry and focus.
internal sealed class SelectionDocument : System.Windows.Controls.StackPanel
{
    internal sealed class Paragraph : System.Windows.Controls.TextBox
    {
        internal string Mode = "";
        protected override AutomationPeer OnCreateAutomationPeer() => new ParagraphPeer(this);
        private sealed class ParagraphPeer(Paragraph owner) : TextBoxAutomationPeer(owner)
        {
            private string Mode => ((Paragraph)Owner).Mode;
            protected override bool IsPasswordCore() => Mode == "password";
            protected override AutomationControlType GetAutomationControlTypeCore() => Mode switch {
                "edit" => AutomationControlType.Edit,
                "button" => AutomationControlType.Button,
                _ => AutomationControlType.Group,
            };
            public override object? GetPattern(PatternInterface pattern)
            {
                if (pattern == PatternInterface.Text) {
                    if (Mode is "copy-only" or "button") return null;
                    if (Mode == "cold") {
                        ((Paragraph)Owner).Mode = "ready";
                        return null;
                    }
                }
                return base.GetPattern(pattern);
            }
        }
    }

    // This fixture requires neither system foreground activation nor SendInput.
    internal static int Run()
    {
        var paragraph = new Paragraph { Name = "Paragraph", Text = "Before 选中的文字 after", IsReadOnly = true, FontSize = 18 };
        var document = new SelectionDocument();
        document.Children.Add(paragraph);
        var window = new System.Windows.Window { Content = document, Width = 520, Height = 180 };
        window.ContentRendered += async (_, _) => {
            try {
                var handle = new WindowInteropHelper(window).Handle;
                int[] Hit(int index) {
                    var box = paragraph.GetRectFromCharacterIndex(index);
                    var p = paragraph.PointToScreen(new System.Windows.Point(box.X, box.Y + box.Height / 2));
                    return [(int)p.X, (int)p.Y];
                }
                foreach (var mode in new[] { "cold", "empty", "null", "full", "caret", "copy-only", "edit", "button", "password" }) {
                    paragraph.Mode = mode;
                    paragraph.Select(7, mode is "caret" or "edit" ? 0 : 5);
                    Console.WriteLine(JsonSerializer.Serialize(new { window = (ulong)handle, pid = Environment.ProcessId,
                        origin = Hit(7), point = Hit(12), text_cursor = true, drag = true, cursor_sampled = true }));
                    if (await Task.Run(Console.ReadLine) != "next") break;
                }
            } finally { window.Close(); }
        };
        return new System.Windows.Application().Run(window);
    }
    protected override AutomationPeer OnCreateAutomationPeer() => new DocumentPeer(this);

    private sealed class DocumentPeer(SelectionDocument owner) : FrameworkElementAutomationPeer(owner), ITextProvider
    {
        protected override AutomationControlType GetAutomationControlTypeCore() => AutomationControlType.Document;
        protected override string GetClassNameCore() => nameof(SelectionDocument);
        public override object? GetPattern(PatternInterface pattern) =>
            pattern == PatternInterface.Text ? this : base.GetPattern(pattern);
        public SupportedTextSelection SupportedTextSelection => SupportedTextSelection.Single;
        public ITextRangeProvider[] GetSelection()
        {
            var paragraph = (Paragraph)((SelectionDocument)Owner).Children[0];
            if (paragraph.Mode == "null") return null!;
            if (paragraph.Mode is not ("full" or "edit")) return [];
            var provider = (ITextProvider)CreatePeerForElement(paragraph)!.GetPattern(PatternInterface.Text)!;
            return [provider.DocumentRange];
        }
        public ITextRangeProvider[] GetVisibleRanges() => [];
        public ITextRangeProvider DocumentRange => throw new NotSupportedException();
        public ITextRangeProvider RangeFromChild(IRawElementProviderSimple child) => throw new NotSupportedException();
        public ITextRangeProvider RangeFromPoint(System.Windows.Point point) => throw new NotSupportedException();
    }
}
