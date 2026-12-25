import { FormModal } from "@goboard/shared/components/dialog"
import {
  CheckboxField,
  InputField,
  MultiSelectField,
  SelectField,
} from "@goboard/shared/components/fields"
import { TagsField } from "@goboard/shared/components/tags-field"
import type { FormValues } from "@goboard/shared/lib/form-values"
import { t } from "@goboard/shared/lib/i18n"
import { Rate } from "@goboard/shared/lib/units"
import { useState } from "react"

import type { Group } from "../api/groups"
import { serversApi, type ServerPatch } from "../api/servers"

export function ServerBatchModal({
  ids,
  groups,
  onDone,
  onClose,
}: {
  ids: number[]
  groups: Group[]
  onDone: () => void
  onClose: () => void
}) {
  const [changing, setChanging] = useState({ groups: false, tags: false })

  // 只提交要修改的内容
  function patchOf(values: FormValues): ServerPatch {
    const flag = (name: "visible" | "enabled") =>
      values.text(name) !== "" && { [name]: values.text(name) === "true" }
    return {
      ...flag("visible"),
      ...flag("enabled"),
      ...(values.text("rate") !== "" && {
        rate_percent: Rate.parse(values.text("rate")),
      }),
      ...(changing.groups && { group_ids: values.list("groups").map(Number) }),
      ...(changing.tags && { tags: values.list("tags") }),
    }
  }

  return (
    <FormModal
      title={t("批量修改 {{count}} 个节点", { count: ids.length })}
      onClose={onClose}
      onSubmit={async (values) => {
        await serversApi.batchUpdate(ids, patchOf(values))
        onDone()
      }}
    >
      <SelectField label={t("对用户显示")} name="visible">
        <option value="">{t("不修改")}</option>
        <option value="true">{t("显示")}</option>
        <option value="false">{t("隐藏")}</option>
      </SelectField>
      <SelectField label={t("启用")} name="enabled">
        <option value="">{t("不修改")}</option>
        <option value="true">{t("启用")}</option>
        <option value="false">{t("停用")}</option>
      </SelectField>
      <InputField
        label={t("基础倍率")}
        name="rate"
        type="number"
        inputMode="decimal"
        min={0}
        max={1000}
        step={0.01}
        suffix={t("倍")}
        placeholder={t("不修改")}
        fieldClassName="sm:col-span-2"
      />
      <div className="grid gap-2 sm:col-span-2">
        <CheckboxField
          label={t("修改权限组")}
          checked={changing.groups}
          onChange={(event) =>
            setChanging({ ...changing, groups: event.target.checked })
          }
        />
        {changing.groups && (
          <MultiSelectField
            label={t("权限组")}
            name="groups"
            options={groups.map(({ id, name }) => ({ value: id, label: name }))}
          />
        )}
        <CheckboxField
          label={t("修改标签")}
          checked={changing.tags}
          onChange={(event) =>
            setChanging({ ...changing, tags: event.target.checked })
          }
        />
        {changing.tags && (
          <TagsField label={t("标签")} name="tags" maxLength={64} />
        )}
      </div>
    </FormModal>
  )
}
