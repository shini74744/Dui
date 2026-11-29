package controller

import (
	"encoding/json"
	"fmt"
	"strconv"

	"x-ui/database/model"
	"x-ui/web/clientbot"
	"x-ui/web/job"
	"x-ui/web/service"
	"x-ui/web/session"

	"github.com/gin-gonic/gin"
)

type InboundController struct {
	inboundService service.InboundService
	xrayService    service.XrayService
}

func NewInboundController(g *gin.RouterGroup) *InboundController {
	a := &InboundController{}
	a.initRouter(g)
	return a
}

func (a *InboundController) initRouter(g *gin.RouterGroup) {
	g.GET("/list", a.getInbounds)
	g.GET("/clientRouteReferences", a.getClientRouteReferences)
	g.GET("/get/:id", a.getInbound)
	g.GET("/getClientTraffics/:email", a.getClientTraffics)
	g.GET("/getClientTrafficsById/:id", a.getClientTrafficsById)

	g.POST("/reorder", a.reorderInbounds)
	g.POST("/add", a.addInbound)
	g.POST("/del/:id", a.delInbound)
	g.POST("/update/:id", a.updateInbound)
	g.POST("/updateRemark/:id", a.updateInboundRemark)
	g.POST("/clientIps/:email", a.getClientIps)
	g.POST("/clearClientIps/:email", a.clearClientIps)
	g.POST("/addClient", a.addInboundClient)
	g.POST("/:id/delClient/:clientId", a.delInboundClient)
	g.POST("/updateClient/:clientId", a.updateInboundClient)
	g.POST("/:id/resetClientTraffic/:email", a.resetClientTraffic)
	g.POST("/resetAllTraffics", a.resetAllTraffics)
	g.POST("/resetAllClientTraffics/:id", a.resetAllClientTraffics)
	g.POST("/delDepletedClients/:id", a.delDepletedClients)
	g.POST("/import", a.importInbound)
	g.POST("/onlines", a.onlines)
	g.GET("/activity", a.activity)
	g.POST("/activity/details", a.activityDetails)
	g.POST("/blacklist/destination", a.manageDestinationBlacklist)
	g.POST("/blacklist/sourceIP", a.manageSourceIPBlacklist)
	g.POST("/clientBot/get", a.getClientBot)
	g.POST("/clientBot/save", a.saveClientBot)
	g.POST("/clientBot/test", a.testClientBot)
	g.POST("/clientBot/unbind", a.unbindClientBot)
	g.POST("/lastOnline", a.lastOnline)
	g.POST("/updateClientTraffic/:email", a.updateClientTraffic)
}

func (a *InboundController) getInbounds(c *gin.Context) {
	user := session.GetLoginUser(c)
	inbounds, err := a.inboundService.GetInbounds(user.Id)
	if err != nil {
		jsonMsg(c, I18nWeb(c, "pages.inbounds.toasts.obtain"), err)
		return
	}
	jsonObj(c, inbounds, nil)
}

func (a *InboundController) reorderInbounds(c *gin.Context) {
	var data struct {
		IDs     string `json:"ids" form:"ids"`
		BaseIDs string `json:"baseIds" form:"baseIds"`
	}
	var ids, base []int
	err := c.ShouldBind(&data)
	if err == nil {
		err = json.Unmarshal([]byte(data.IDs), &ids)
	}
	if err == nil {
		err = json.Unmarshal([]byte(data.BaseIDs), &base)
	}
	if err == nil {
		err = a.inboundService.ReorderInbounds(session.GetLoginUser(c).Id, base, ids)
	}
	if err != nil {
		jsonMsg(c, "排序保存失败", err)
		return
	}
	jsonMsg(c, "排序已保存", nil)
}

func (a *InboundController) updateInboundRemark(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		jsonMsg(c, I18nWeb(c, "somethingWentWrong"), err)
		return
	}
	var data struct {
		Remark *string `json:"remark" form:"remark"`
	}
	if err = c.ShouldBind(&data); err == nil && data.Remark == nil {
		err = fmt.Errorf("remark is required")
	}
	if err == nil {
		err = a.inboundService.UpdateInboundRemark(id, session.GetLoginUser(c).Id, *data.Remark)
	}
	jsonMsg(c, I18nWeb(c, "pages.inbounds.toasts.inboundUpdateSuccess"), err)
}

func (a *InboundController) getClientRouteReferences(c *gin.Context) {
	refs, err := a.inboundService.GetClientRouteReferences(session.GetLoginUser(c).Id)
	jsonObj(c, refs, err)
}

func (a *InboundController) getInbound(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		jsonMsg(c, I18nWeb(c, "get"), err)
		return
	}
	inbound, err := a.inboundService.GetInbound(id)
	if err != nil {
		jsonMsg(c, I18nWeb(c, "pages.inbounds.toasts.obtain"), err)
		return
	}
	jsonObj(c, inbound, nil)
}

func (a *InboundController) getClientTraffics(c *gin.Context) {
	email := c.Param("email")
	clientTraffics, err := a.inboundService.GetClientTrafficByEmail(email)
	if err != nil {
		jsonMsg(c, I18nWeb(c, "pages.inbounds.toasts.trafficGetError"), err)
		return
	}
	jsonObj(c, clientTraffics, nil)
}

func (a *InboundController) getClientTrafficsById(c *gin.Context) {
	id := c.Param("id")
	clientTraffics, err := a.inboundService.GetClientTrafficByID(id)
	if err != nil {
		jsonMsg(c, I18nWeb(c, "pages.inbounds.toasts.trafficGetError"), err)
		return
	}
	jsonObj(c, clientTraffics, nil)
}

func (a *InboundController) addInbound(c *gin.Context) {
	inbound := &model.Inbound{}
	err := c.ShouldBind(inbound)
	if err != nil {
		jsonMsg(c, I18nWeb(c, "pages.inbounds.toasts.inboundCreateSuccess"), err)
		return
	}
	user := session.GetLoginUser(c)
	inbound.UserId = user.Id
	if inbound.Listen == "" || inbound.Listen == "0.0.0.0" || inbound.Listen == "::" || inbound.Listen == "::0" {
		inbound.Tag = fmt.Sprintf("inbound-%v", inbound.Port)
	} else {
		inbound.Tag = fmt.Sprintf("inbound-%v:%v", inbound.Listen, inbound.Port)
	}

	needRestart := false
	inbound, needRestart, err = a.inboundService.AddInbound(inbound)
	if err != nil {
		jsonMsg(c, I18nWeb(c, "somethingWentWrong"), err)
		return
	}
	jsonMsgObj(c, I18nWeb(c, "pages.inbounds.toasts.inboundCreateSuccess"), inbound, nil)
	if needRestart {
		a.xrayService.SetToNeedRestart()
	}
}

func (a *InboundController) delInbound(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		jsonMsg(c, I18nWeb(c, "pages.inbounds.toasts.inboundDeleteSuccess"), err)
		return
	}
	needRestart := true
	needRestart, err = a.inboundService.DelInbound(id)
	if err != nil {
		jsonMsg(c, I18nWeb(c, "somethingWentWrong"), err)
		return
	}
	clientbot.Reconcile()
	jsonMsgObj(c, I18nWeb(c, "pages.inbounds.toasts.inboundDeleteSuccess"), id, nil)
	if needRestart {
		a.xrayService.SetToNeedRestart()
	}
}

func (a *InboundController) updateInbound(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		jsonMsg(c, I18nWeb(c, "pages.inbounds.toasts.inboundUpdateSuccess"), err)
		return
	}
	inbound := &model.Inbound{
		Id: id,
	}
	err = c.ShouldBind(inbound)
	if err != nil {
		jsonMsg(c, I18nWeb(c, "pages.inbounds.toasts.inboundUpdateSuccess"), err)
		return
	}
	needRestart := true
	inbound, needRestart, err = a.inboundService.UpdateInbound(inbound)
	if err != nil {
		jsonMsg(c, I18nWeb(c, "somethingWentWrong"), err)
		return
	}
	jsonMsgObj(c, I18nWeb(c, "pages.inbounds.toasts.inboundUpdateSuccess"), inbound, nil)
	if needRestart {
		a.xrayService.SetToNeedRestart()
	}
}

func (a *InboundController) getClientIps(c *gin.Context) {
	email := c.Param("email")

	ips, err := a.inboundService.GetInboundClientIps(email)
	if err != nil || ips == "" {
		jsonObj(c, "No IP Record", nil)
		return
	}

	jsonObj(c, ips, nil)
}

func (a *InboundController) clearClientIps(c *gin.Context) {
	email := c.Param("email")

	err := a.inboundService.ClearClientIps(email)
	if err != nil {
		jsonMsg(c, I18nWeb(c, "pages.inbounds.toasts.updateSuccess"), err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.inbounds.toasts.logCleanSuccess"), nil)
}

func (a *InboundController) addInboundClient(c *gin.Context) {
	data := &model.Inbound{}
	err := c.ShouldBind(data)
	if err != nil {
		jsonMsg(c, I18nWeb(c, "pages.inbounds.toasts.inboundUpdateSuccess"), err)
		return
	}

	needRestart := true

	needRestart, err = a.inboundService.AddInboundClient(data)
	if err != nil {
		jsonMsg(c, I18nWeb(c, "somethingWentWrong"), err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.inbounds.toasts.inboundClientAddSuccess"), nil)
	if needRestart {
		a.xrayService.SetToNeedRestart()
	}
}

func (a *InboundController) delInboundClient(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		jsonMsg(c, I18nWeb(c, "pages.inbounds.toasts.inboundUpdateSuccess"), err)
		return
	}
	clientId := c.Param("clientId")

	needRestart := true

	needRestart, err = a.inboundService.DelInboundClient(id, clientId)
	if err != nil {
		jsonMsg(c, I18nWeb(c, "somethingWentWrong"), err)
		return
	}
	clientbot.Reconcile()
	jsonMsg(c, I18nWeb(c, "pages.inbounds.toasts.inboundClientDeleteSuccess"), nil)
	if needRestart {
		a.xrayService.SetToNeedRestart()
	}
}

func (a *InboundController) updateInboundClient(c *gin.Context) {
	clientId := c.Param("clientId")

	inbound := &model.Inbound{}
	err := c.ShouldBind(inbound)
	if err != nil {
		jsonMsg(c, I18nWeb(c, "pages.inbounds.toasts.inboundUpdateSuccess"), err)
		return
	}

	needRestart := true

	needRestart, err = a.inboundService.UpdateInboundClient(inbound, clientId)
	if err != nil {
		jsonMsg(c, I18nWeb(c, "somethingWentWrong"), err)
		return
	}
	clientbot.Reconcile()
	jsonMsg(c, I18nWeb(c, "pages.inbounds.toasts.inboundClientUpdateSuccess"), nil)
	if needRestart {
		a.xrayService.SetToNeedRestart()
	}
}

func (a *InboundController) resetClientTraffic(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		jsonMsg(c, I18nWeb(c, "pages.inbounds.toasts.inboundUpdateSuccess"), err)
		return
	}
	email := c.Param("email")

	needRestart, err := a.inboundService.ResetClientTraffic(id, email)
	if err != nil {
		jsonMsg(c, I18nWeb(c, "somethingWentWrong"), err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.inbounds.toasts.resetInboundClientTrafficSuccess"), nil)
	if needRestart {
		a.xrayService.SetToNeedRestart()
	}
}

func (a *InboundController) resetAllTraffics(c *gin.Context) {
	err := a.inboundService.ResetAllTraffics()
	if err != nil {
		jsonMsg(c, I18nWeb(c, "somethingWentWrong"), err)
		return
	} else {
		a.xrayService.SetToNeedRestart()
	}
	jsonMsg(c, I18nWeb(c, "pages.inbounds.toasts.resetAllTrafficSuccess"), nil)
}

func (a *InboundController) resetAllClientTraffics(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		jsonMsg(c, I18nWeb(c, "pages.inbounds.toasts.inboundUpdateSuccess"), err)
		return
	}

	err = a.inboundService.ResetAllClientTraffics(id)
	if err != nil {
		jsonMsg(c, I18nWeb(c, "somethingWentWrong"), err)
		return
	} else {
		a.xrayService.SetToNeedRestart()
	}
	jsonMsg(c, I18nWeb(c, "pages.inbounds.toasts.resetAllClientTrafficSuccess"), nil)
}

func (a *InboundController) importInbound(c *gin.Context) {
	inbound := &model.Inbound{}
	err := json.Unmarshal([]byte(c.PostForm("data")), inbound)
	if err != nil {
		jsonMsg(c, I18nWeb(c, "somethingWentWrong"), err)
		return
	}
	user := session.GetLoginUser(c)
	inbound.Id = 0
	inbound.UserId = user.Id
	if inbound.Listen == "" || inbound.Listen == "0.0.0.0" || inbound.Listen == "::" || inbound.Listen == "::0" {
		inbound.Tag = fmt.Sprintf("inbound-%v", inbound.Port)
	} else {
		inbound.Tag = fmt.Sprintf("inbound-%v:%v", inbound.Listen, inbound.Port)
	}

	for index := range inbound.ClientStats {
		inbound.ClientStats[index].Id = 0
		inbound.ClientStats[index].Enable = true
	}

	needRestart := false
	inbound, needRestart, err = a.inboundService.AddInbound(inbound)
	jsonMsgObj(c, I18nWeb(c, "pages.inbounds.toasts.inboundCreateSuccess"), inbound, err)
	if err == nil && needRestart {
		a.xrayService.SetToNeedRestart()
	}
}

func (a *InboundController) delDepletedClients(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		jsonMsg(c, I18nWeb(c, "pages.inbounds.toasts.inboundUpdateSuccess"), err)
		return
	}
	err = a.inboundService.DelDepletedClients(id)
	if err != nil {
		jsonMsg(c, I18nWeb(c, "somethingWentWrong"), err)
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.inbounds.toasts.delDepletedClientsSuccess"), nil)
}

func (a *InboundController) onlines(c *gin.Context) {
	jsonObj(c, a.inboundService.GetOnlineClients(), nil)
}

func (a *InboundController) activity(c *gin.Context) {
	jsonObj(c, job.GetInboundActivityStats(), nil)
}

type activityDetailsForm struct {
	InboundID int    `json:"inboundId" form:"inboundId"`
	Email     string `json:"email" form:"email"`
	AllUsers  bool   `json:"allUsers" form:"allUsers"`
	WithGeo   bool   `json:"withGeo" form:"withGeo"`
}

func (a *InboundController) activityDetails(c *gin.Context) {
	form := &activityDetailsForm{}
	if err := c.ShouldBind(form); err != nil {
		jsonMsg(c, "连接详情参数无效", err)
		return
	}
	if form.InboundID <= 0 {
		jsonMsg(c, "连接详情参数无效", fmt.Errorf("invalid inbound id"))
		return
	}
	if form.AllUsers {
		if form.Email != "" {
			jsonMsg(c, "请选择全部用户或单个用户", fmt.Errorf("conflicting activity filters"))
			return
		}
		details, err := job.GetInboundActivityDetails(form.InboundID, form.WithGeo)
		jsonObj(c, details, err)
		return
	}
	details, err := job.GetClientActivityDetails(form.InboundID, form.Email, form.WithGeo)
	jsonObj(c, details, err)
}

type destinationBlacklistForm struct {
	Action    string `json:"action" form:"action"`
	Scope     string `json:"scope" form:"scope"`
	InboundID int    `json:"inboundId" form:"inboundId"`
	Email     string `json:"email" form:"email"`
	Value     string `json:"value" form:"value"`
}

type sourceIPBlacklistForm struct {
	Action string `json:"action" form:"action"`
	IP     string `json:"ip" form:"ip"`
}

func (a *InboundController) manageDestinationBlacklist(c *gin.Context) {
	form := &destinationBlacklistForm{}
	if err := c.ShouldBind(form); err != nil {
		jsonMsg(c, "黑名单参数无效", err)
		return
	}
	svc := &service.ManagedBlacklistService{}
	var err error
	switch form.Action {
	case "add":
		err = svc.AddDestination(form.InboundID, form.Email, form.Value, form.Scope)
	case "remove":
		err = svc.RemoveDestination(form.InboundID, form.Email, form.Value, form.Scope)
	default:
		err = fmt.Errorf("不支持的黑名单操作")
	}
	if err != nil {
		jsonMsg(c, "黑名单操作失败", err)
		return
	}
	jsonObj(c, svc.DestinationStatus(form.InboundID, form.Email, form.Value), nil)
}

func (a *InboundController) manageSourceIPBlacklist(c *gin.Context) {
	form := &sourceIPBlacklistForm{}
	if err := c.ShouldBind(form); err != nil {
		jsonMsg(c, "来源 IP 黑名单参数无效", err)
		return
	}
	svc := &service.ManagedBlacklistService{}
	var err error
	switch form.Action {
	case "add":
		err = svc.AddSourceIP(form.IP)
	case "remove":
		err = svc.RemoveSourceIP(form.IP)
	default:
		err = fmt.Errorf("不支持的黑名单操作")
	}
	if err != nil {
		jsonMsg(c, "来源 IP 黑名单操作失败", err)
		return
	}
	jsonObj(c, svc.SourceIPStatus(form.IP), nil)
}

type clientBotForm struct {
	InboundID int    `json:"inboundId" form:"inboundId"`
	Email     string `json:"email" form:"email"`
	Enabled   bool   `json:"enabled" form:"enabled"`
	Mode      string `json:"mode" form:"mode"`
	BotToken  string `json:"botToken" form:"botToken"`
	ChatID    int64  `json:"chatId" form:"chatId"`
}

func (a *InboundController) getClientBot(c *gin.Context) {
	form := &clientBotForm{}
	if err := c.ShouldBind(form); err != nil {
		jsonMsg(c, "客户端机器人参数无效", err)
		return
	}
	view, err := clientbot.GetConfig(form.InboundID, form.Email)
	jsonObj(c, view, err)
}

func (a *InboundController) saveClientBot(c *gin.Context) {
	form := &clientBotForm{}
	if err := c.ShouldBind(form); err != nil {
		jsonMsg(c, "客户端机器人参数无效", err)
		return
	}
	view, err := clientbot.SaveConfig(form.InboundID, form.Email, form.Enabled, form.Mode, form.BotToken, form.ChatID)
	jsonObj(c, view, err)
}

func (a *InboundController) testClientBot(c *gin.Context) {
	form := &clientBotForm{}
	if err := c.ShouldBind(form); err != nil {
		jsonMsg(c, "客户端机器人参数无效", err)
		return
	}
	username, err := clientbot.TestConfig(form.Mode, form.BotToken, form.ChatID)
	jsonObj(c, map[string]any{"username": username}, err)
}

func (a *InboundController) unbindClientBot(c *gin.Context) {
	form := &clientBotForm{}
	if err := c.ShouldBind(form); err != nil {
		jsonMsg(c, "客户端机器人参数无效", err)
		return
	}
	err := clientbot.Unbind(form.InboundID, form.Email)
	jsonObj(c, map[string]any{"unbound": err == nil}, err)
}

func (a *InboundController) lastOnline(c *gin.Context) {
	data, err := a.inboundService.GetClientsLastOnline()
	jsonObj(c, data, err)
}

func (a *InboundController) updateClientTraffic(c *gin.Context) {
	email := c.Param("email")

	// Define the request structure for traffic update
	type TrafficUpdateRequest struct {
		Upload   int64 `json:"upload"`
		Download int64 `json:"download"`
	}

	var request TrafficUpdateRequest
	err := c.ShouldBindJSON(&request)
	if err != nil {
		jsonMsg(c, I18nWeb(c, "pages.inbounds.toasts.inboundUpdateSuccess"), err)
		return
	}

	err = a.inboundService.UpdateClientTrafficByEmail(email, request.Upload, request.Download)
	if err != nil {
		jsonMsg(c, I18nWeb(c, "somethingWentWrong"), err)
		return
	}

	jsonMsg(c, I18nWeb(c, "pages.inbounds.toasts.inboundClientUpdateSuccess"), nil)
}
