import QtQuick
import QtQuick.Controls as Controls
import qs.Commons

Controls.ComboBox {
  id: root
  property string hintRole: ""
  function optionHint(index, label, truncated) {
    var row=hintRole && model && index>=0 ? model[index] : null
    return (row && row[hintRole]) || (truncated ? label : "")
  }
  implicitHeight: Style.space(38)
  leftPadding: Style.space(12)
  rightPadding: Style.space(32)
  hoverEnabled: true
  contentItem: Readout { value: root.displayText; hint:root.optionHint(root.currentIndex,value,truncated || value!==text); verticalAlignment: Text.AlignVCenter; elide: Text.ElideRight; wrapMode: Text.NoWrap }
  indicator: Label { text: "⌄"; x: root.width - width - Style.space(12); y: (root.height - height) / 2; secondary: true }
  background: Rectangle { radius: Style.space(6); color: root.hovered ? Design.raised : Design.surface; border.color: root.activeFocus ? Design.accent : Design.line }
  delegate: Controls.ItemDelegate {
    id: choice
    required property int index
    required property var modelData
    width: ListView.view ? ListView.view.width : root.width
    implicitHeight: Style.space(36)
    text: root.textRole ? modelData[root.textRole] : modelData
    highlighted: root.highlightedIndex === index
    contentItem: Readout { value: choice.text; hint:root.optionHint(choice.index,value,truncated || value!==text); elide: Text.ElideRight; wrapMode: Text.NoWrap; verticalAlignment: Text.AlignVCenter }
    background: Rectangle { color: choice.highlighted ? Design.raised : Design.background }
  }
  popup: Controls.Popup {
    y: root.height + Style.space(4); width: root.width; padding: Style.space(4)
    implicitHeight: Math.min(contentItem.implicitHeight + topPadding + bottomPadding, Style.space(260))
    contentItem: ListView {
      clip: true; implicitHeight: contentHeight
      model: root.popup.visible ? root.delegateModel : null
      currentIndex: root.highlightedIndex
      Controls.ScrollIndicator.vertical: Controls.ScrollIndicator {}
    }
    background: Rectangle { color: Design.background; radius: Style.space(6); border.color: Design.line }
  }
}
